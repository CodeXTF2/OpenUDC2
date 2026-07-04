package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"

	adaptix "github.com/Adaptix-Framework/axc2"
)

type Teamserver interface {
	TsAgentIsExists(agentId string) bool
	TsAgentCreate(agentCrc string, agentId string, beat []byte, listenerName string, ExternalIP string, Async bool) (adaptix.AgentData, error)
	TsAgentProcessData(agentId string, bodyData []byte) error
	TsAgentSetTick(agentId string, listenerName string) error
	TsAgentGetHostedAll(agentId string, maxDataSize int) ([]byte, error)
}

type PluginListener struct{}

var (
	ModuleDir       string
	ListenerDataDir string
	Ts              Teamserver
)

func InitPlugin(ts any, moduleDir string, listenerDir string) adaptix.PluginListener {
	ModuleDir = moduleDir
	ListenerDataDir = listenerDir
	Ts = ts.(Teamserver)
	return &PluginListener{}
}

func (p *PluginListener) Create(name string, config string, customData []byte) (adaptix.ExtenderListener, adaptix.ListenerData, []byte, error) {
	var (
		listener     *Listener
		listenerData adaptix.ListenerData
		customdData  []byte
		conf         TransportConfig
		err          error
	)

	if customData == nil {
		if err = validConfig(config); err != nil {
			return nil, listenerData, customdData, err
		}
		if err = json.Unmarshal([]byte(config), &conf); err != nil {
			return nil, listenerData, customdData, err
		}
		conf.Protocol = "OpenUDC2"
	} else if err = json.Unmarshal(customData, &conf); err != nil {
		return nil, listenerData, customdData, err
	}
	if err = validateTransportConfig(conf); err != nil {
		return nil, listenerData, customdData, err
	}
	if err = ensureEncryptKey(&conf); err != nil {
		return nil, listenerData, customdData, err
	}

	transport := &TransportUDC2{
		Name:    name,
		Config:  conf,
		Active:  false,
		clients: make(map[string]*clientConn),
	}

	listenerData = adaptix.ListenerData{
		BindHost:  "0.0.0.0",
		BindPort:  strconv.Itoa(transport.Config.Port),
		AgentAddr: fmt.Sprintf("0.0.0.0:%d", transport.Config.Port),
		Protocol:  "OpenUDC2",
		Status:    "Stopped",
	}

	var buffer bytes.Buffer
	if err = json.NewEncoder(&buffer).Encode(transport.Config); err != nil {
		return nil, listenerData, customdData, err
	}
	customdData = buffer.Bytes()

	listener = &Listener{transport: transport}
	return listener, listenerData, customdData, nil
}

func (l *Listener) Start() error {
	return l.transport.Start(l)
}

func (l *Listener) Edit(config string) (adaptix.ListenerData, []byte, error) {
	var (
		listenerData adaptix.ListenerData
		customdData  []byte
		conf         TransportConfig
		err          error
	)

	if err = validConfig(config); err != nil {
		return listenerData, customdData, err
	}
	if err = json.Unmarshal([]byte(config), &conf); err != nil {
		return listenerData, customdData, err
	}
	conf.Protocol = "OpenUDC2"
	conf.EncryptKey = l.transport.Config.EncryptKey
	l.transport.Config = conf

	listenerData = adaptix.ListenerData{
		BindHost:  "0.0.0.0",
		BindPort:  strconv.Itoa(l.transport.Config.Port),
		AgentAddr: fmt.Sprintf("0.0.0.0:%d", l.transport.Config.Port),
		Protocol:  "OpenUDC2",
		Status:    "Listen",
	}
	if !l.transport.Active {
		listenerData.Status = "Closed"
	}

	var buffer bytes.Buffer
	if err = json.NewEncoder(&buffer).Encode(l.transport.Config); err != nil {
		return listenerData, customdData, err
	}
	customdData = buffer.Bytes()
	return listenerData, customdData, nil
}

func (l *Listener) Stop() error {
	return l.transport.Stop()
}

func (l *Listener) GetProfile() ([]byte, error) {
	var buffer bytes.Buffer
	err := json.NewEncoder(&buffer).Encode(l.transport.Config)
	if err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func (l *Listener) InternalHandler(data []byte) (string, error) {
	agentId, sessionKey, err := l.InitSession(data)
	zeroBytes(sessionKey)
	return agentId, err
}

func (l *Listener) InitSession(data []byte) (string, []byte, error) {
	key, err := hex.DecodeString(l.transport.Config.EncryptKey)
	if err != nil {
		return "", nil, err
	}
	defer zeroBytes(key)

	agentInfo, err := rc4Crypt(data, key)
	if err != nil {
		return "", nil, err
	}
	defer zeroBytes(agentInfo)
	if len(agentInfo) < beatSessionKeyOffset+sessionKeySize {
		return "", nil, fmt.Errorf("metadata too short")
	}

	agentType := fmt.Sprintf("%08x", uint(binary.BigEndian.Uint32(agentInfo[:4])))
	agentId := fmt.Sprintf("%08x", uint(binary.BigEndian.Uint32(agentInfo[4:8])))
	beat := make([]byte, len(agentInfo)-8+len(openUDC2TransactionMarker))
	copy(beat, agentInfo[8:])
	copy(beat[len(agentInfo)-8:], []byte(openUDC2TransactionMarker))

	if !Ts.TsAgentIsExists(agentId) {
		if _, err = Ts.TsAgentCreate(agentType, agentId, beat, l.transport.Name, "", true); err != nil {
			return agentId, nil, err
		}
	}

	sessionKey := make([]byte, sessionKeySize)
	copy(sessionKey, agentInfo[beatSessionKeyOffset:beatSessionKeyOffset+sessionKeySize])
	return agentId, sessionKey, nil
}
