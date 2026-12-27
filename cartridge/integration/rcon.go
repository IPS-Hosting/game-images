package integration

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"net"
	"time"

	"github.com/gorcon/rcon"
)

// rcon runs one command over an RCON source and returns the answer.
func (e *Engine) rcon(ctx context.Context, id string, command string, values Values) (string, error) {
	source := e.integration.Sources[id]
	password := values.Settings[source.PasswordSetting]
	if password == "" {
		return "", ErrUnavailable
	}
	port, err := containerPort(source, values.Ports)
	if err != nil {
		return "", err
	}
	address, err := e.host.Address(ctx, port)
	if err != nil {
		return "", err
	}
	if source.Dialect == DialectBattlEye {
		return battlEye(ctx, address, password, command)
	}
	conn, err := rcon.Dial(address, password, rcon.SetDialTimeout(readTimeout), rcon.SetDeadline(readTimeout))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	return conn.Execute(command)
}

// BattlEye RCon (https://www.battleye.com/downloads/BERConProtocol.txt): UDP packets "BE", the CRC32 of the rest and
// 0xFF, the type and the payload.
const (
	battlEyeLogin   = 0
	battlEyeCommand = 1
	battlEyeMessage = 2
)

func battlEyePacket(kind byte, payload []byte) []byte {
	rest := append([]byte{0xff, kind}, payload...)
	packet := binary.LittleEndian.AppendUint32([]byte("BE"), crc32.ChecksumIEEE(rest))
	return append(packet, rest...)
}

func battlEye(ctx context.Context, address string, password string, command string) (string, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "udp", address)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	deadline := time.Now().Add(readTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return "", err
	}
	if _, err := conn.Write(battlEyePacket(battlEyeLogin, []byte(password))); err != nil {
		return "", err
	}
	buffer := make([]byte, 65536)
	parts := map[byte]string{}
	loggedIn := false
	for {
		n, err := conn.Read(buffer)
		if err != nil {
			return "", err
		}
		packet := buffer[:n]
		if n < 9 || string(packet[:2]) != "BE" || binary.LittleEndian.Uint32(packet[2:6]) != crc32.ChecksumIEEE(packet[6:]) {
			continue
		}
		kind, payload := packet[7], packet[8:]
		switch kind {
		case battlEyeLogin:
			if payload[0] != 1 {
				return "", errors.New("the RCon password was refused")
			}
			if loggedIn {
				continue
			}
			loggedIn = true
			if _, err := conn.Write(battlEyePacket(battlEyeCommand, append([]byte{0}, command...))); err != nil {
				return "", err
			}
		case battlEyeMessage:
			// The server repeats its messages until they are confirmed and drops the client otherwise.
			if _, err := conn.Write(battlEyePacket(battlEyeMessage, payload[:1])); err != nil {
				return "", err
			}
		case battlEyeCommand:
			payload = payload[1:]
			if len(payload) < 3 || payload[0] != 0 {
				return string(payload), nil
			}
			total, index := payload[1], payload[2]
			if index >= total {
				return "", fmt.Errorf("invalid RCon answer")
			}
			parts[index] = string(payload[3:])
			if len(parts) == int(total) {
				answer := ""
				for n := byte(0); n < total; n++ {
					answer += parts[n]
				}
				return answer, nil
			}
		}
	}
}
