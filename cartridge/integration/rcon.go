package integration

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"os"
	"strings"
	"time"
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
	return sourceRcon(ctx, address, password, command)
}

// deadline is the end of a request: readTimeout or the end of the context.
func deadline(ctx context.Context) time.Time {
	end := time.Now().Add(readTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(end) {
		return d
	}
	return end
}

// Source RCON (https://developer.valvesoftware.com/wiki/Source_RCON_Protocol): TCP packets of a size, an id, a type and
// a text that ends with two zero bytes. The customer controls the server, so no size it sends is trusted.
const (
	sourceRconAnswer  = 0
	sourceRconCommand = 2 // also the type of the answer to a login
	sourceRconLogin   = 3

	sourceRconMaxPacket = 64 << 10
	// sourceRconFullPacket is the length of a text from which another packet may follow: servers split at 4096 bytes.
	sourceRconFullPacket = 3700
	sourceRconMoreWait   = 300 * time.Millisecond
)

func sourceRcon(ctx context.Context, address string, password string, command string) (string, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	end := deadline(ctx)
	if err := conn.SetDeadline(end); err != nil {
		return "", err
	}
	const login, request = 1, 2
	if err := writeSourceRcon(conn, login, sourceRconLogin, password); err != nil {
		return "", err
	}
	for {
		id, kind, _, err := readSourceRcon(conn)
		if err != nil {
			return "", err
		}
		// Some servers send an empty answer before the result of the login.
		if kind != sourceRconCommand {
			continue
		}
		if id != login {
			return "", errors.New("the RCON password was refused")
		}
		break
	}
	if err := writeSourceRcon(conn, request, sourceRconCommand, command); err != nil {
		return "", err
	}
	var answer strings.Builder
	answered := false
	for {
		id, kind, text, err := readSourceRcon(conn)
		if err != nil {
			if answered && errors.Is(err, os.ErrDeadlineExceeded) {
				return answer.String(), nil
			}
			return "", err
		}
		if id != request || kind != sourceRconAnswer {
			continue
		}
		answered = true
		if answer.Len()+len(text) > maxReadSize {
			return "", errors.New("the RCON answer is too large")
		}
		answer.WriteString(text)
		if len(text) < sourceRconFullPacket {
			return answer.String(), nil
		}
		more := time.Now().Add(sourceRconMoreWait)
		if more.After(end) {
			more = end
		}
		if err := conn.SetReadDeadline(more); err != nil {
			return "", err
		}
	}
}

func writeSourceRcon(w io.Writer, id int32, kind int32, text string) error {
	packet := binary.LittleEndian.AppendUint32(nil, uint32(len(text)+10))
	packet = binary.LittleEndian.AppendUint32(packet, uint32(id))
	packet = binary.LittleEndian.AppendUint32(packet, uint32(kind))
	packet = append(packet, text...)
	_, err := w.Write(append(packet, 0, 0))
	return err
}

func readSourceRcon(r io.Reader) (id int32, kind int32, text string, err error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, 0, "", err
	}
	size := binary.LittleEndian.Uint32(head[:])
	if size < 10 || size > sourceRconMaxPacket {
		return 0, 0, "", errors.New("invalid RCON packet")
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, 0, "", err
	}
	id, kind = int32(binary.LittleEndian.Uint32(body)), int32(binary.LittleEndian.Uint32(body[4:]))
	return id, kind, strings.TrimRight(string(body[8:]), "\x00"), nil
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
	if err := conn.SetDeadline(deadline(ctx)); err != nil {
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
