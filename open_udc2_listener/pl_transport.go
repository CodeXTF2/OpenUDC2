package main

import (
	"crypto/rand"
	"crypto/rc4"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
)

type Listener struct {
	transport *TransportUDC2
}

type TransportUDC2 struct {
	Config   TransportConfig
	Name     string
	Active   bool
	listener net.Listener
	mu       sync.Mutex
	clients  map[string]*clientConn
}

type clientConn struct {
	conn       net.Conn
	agentId    string
	sessionKey []byte
}

type TransportConfig struct {
	Port       int    `json:"port_bind"`
	EncryptKey string `json:"encrypt_key"`
	Protocol   string `json:"protocol"`
}

const (
	openUDC2TransactionMarker = "OpenUDC2"
	udc2MaxFrameSize          = 10 * 1024 * 1024
	udc2TaskMaxSize           = 0x100000
	beatSessionKeyOffset      = 48
	sessionKeySize            = 16
)

func validConfig(config string) error {
	var conf TransportConfig
	if err := json.Unmarshal([]byte(config), &conf); err != nil {
		return err
	}
	return validateTransportConfig(conf)
}

func validateTransportConfig(conf TransportConfig) error {
	if conf.Port < 1 || conf.Port > 65535 {
		return errors.New("Port must be in the range 1-65535")
	}
	if conf.EncryptKey != "" {
		key, err := hex.DecodeString(conf.EncryptKey)
		if err != nil {
			return fmt.Errorf("invalid encrypt_key: %w", err)
		}
		if len(key) != sessionKeySize {
			return errors.New("encrypt_key must decode to 16 bytes")
		}
	}
	return nil
}

func ensureEncryptKey(conf *TransportConfig) error {
	if conf.EncryptKey != "" {
		return nil
	}
	key := make([]byte, sessionKeySize)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	conf.EncryptKey = hex.EncodeToString(key)
	zeroBytes(key)
	return nil
}

func (t *TransportUDC2) Start(l *Listener) error {
	t.mu.Lock()
	if t.Active {
		t.mu.Unlock()
		return nil
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", t.Config.Port))
	if err != nil {
		t.mu.Unlock()
		return err
	}
	t.listener = ln
	t.Active = true
	t.mu.Unlock()

	go t.acceptLoop(l)
	return nil
}

func (t *TransportUDC2) Stop() error {
	t.mu.Lock()
	t.Active = false
	ln := t.listener
	t.listener = nil
	for agentId, client := range t.clients {
		zeroBytes(client.sessionKey)
		_ = client.conn.Close()
		delete(t.clients, agentId)
	}
	t.mu.Unlock()

	if ln != nil {
		return ln.Close()
	}
	return nil
}

func (t *TransportUDC2) acceptLoop(l *Listener) {
	for {
		conn, err := t.listener.Accept()
		if err != nil {
			t.mu.Lock()
			active := t.Active
			t.mu.Unlock()
			if !active {
				return
			}
			fmt.Printf("[DEBUG] OpenUDC2 accept failed: %v\n", err)
			continue
		}
		go t.handleConnection(l, conn)
	}
}

func (t *TransportUDC2) handleConnection(l *Listener, conn net.Conn) {
	var client *clientConn
	defer func() {
		if client != nil {
			t.mu.Lock()
			if current := t.clients[client.agentId]; current == client {
				delete(t.clients, client.agentId)
			}
			t.mu.Unlock()
			zeroBytes(client.sessionKey)
		}
		_ = conn.Close()
	}()

	handshake, err := readFrame(conn)
	if err != nil || string(handshake) != "go" {
		return
	}

	firstFrame, err := readFrame(conn)
	if err != nil {
		return
	}

	agentId, sessionKey, err := l.InitSession(firstFrame)
	if err != nil || agentId == "" || len(sessionKey) != sessionKeySize {
		zeroBytes(sessionKey)
		return
	}
	client = &clientConn{conn: conn, agentId: agentId, sessionKey: sessionKey}

	t.mu.Lock()
	t.clients[agentId] = client
	t.mu.Unlock()

	if err := t.writeEncryptedTasks(client); err != nil {
		return
	}

	for {
		frameData, err := readFrame(conn)
		if err != nil {
			return
		}

		if len(frameData) > 0 {
			if err := Ts.TsAgentProcessData(client.agentId, frameData); err != nil {
				return
			}
		}

		if err := t.writeEncryptedTasks(client); err != nil {
			return
		}
	}
}

func (t *TransportUDC2) writeEncryptedTasks(client *clientConn) error {
	_ = Ts.TsAgentSetTick(client.agentId, t.Name)

	responsePlain, err := Ts.TsAgentGetHostedAll(client.agentId, udc2TaskMaxSize)
	if err != nil {
		responsePlain = []byte{}
	}

	return writeFrame(client.conn, responsePlain)
}

func readFrame(conn net.Conn) ([]byte, error) {
	lenBuf := make([]byte, 4)
	if _, err := io.ReadFull(conn, lenBuf); err != nil {
		return nil, err
	}
	frameLen := binary.LittleEndian.Uint32(lenBuf)
	if frameLen > udc2MaxFrameSize {
		return nil, errors.New("frame too large")
	}
	payload := make([]byte, frameLen)
	if _, err := io.ReadFull(conn, payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func writeFrame(conn net.Conn, payload []byte) error {
	frame := make([]byte, 4+len(payload))
	binary.LittleEndian.PutUint32(frame[:4], uint32(len(payload)))
	copy(frame[4:], payload)
	_, err := conn.Write(frame)
	return err
}

func rc4Crypt(data []byte, key []byte) ([]byte, error) {
	cipher, err := rc4.NewCipher(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(data))
	cipher.XORKeyStream(out, data)
	return out, nil
}

func zeroBytes(data []byte) {
	for i := range data {
		data[i] = 0
	}
}
