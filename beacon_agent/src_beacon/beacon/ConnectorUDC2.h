#pragma once

#include <windows.h>
#include "Connector.h"
#include "AgentConfig.h"
#include "bof_loader.h"

typedef int(*UDC2ProxyCall)(const char* sendBuf, int sendBufLen, char* recvBuf, int recvBufMaxLen);
typedef void(*UDC2ProxyClose)();

typedef struct _UDC2_INFO {
	DWORD version;
	UDC2ProxyCall proxyCall;
	UDC2ProxyClose proxyClose;
} UDC2_INFO, *PUDC2_INFO;

class ConnectorUDC2 : public Connector
{
	BYTE* coffData = nullptr;
	ULONG coffDataSize = 0;
	BOF_PERSISTENT_CONTEXT context;
	UDC2_INFO info;
	BOOL initialized = FALSE;
	BOOL connected = FALSE;
	BOOL sessionStarted = FALSE;

	BYTE* beat = nullptr;
	ULONG beatSize = 0;

	BYTE* recvData = nullptr;
	int recvSize = 0;
	ULONG allocaSize = 0;

	static const int PROXY_RECV_BUF_SIZE = 1024 * 1024;
	BYTE* proxyRecvBuf = nullptr;

public:
	ConnectorUDC2();

	BOOL SetProfile(void* profile, BYTE* beat, ULONG beatSize) override;
	BOOL WaitForConnection() override;
	BOOL IsConnected() override;
	void Disconnect() override;
	void Exchange(BYTE* plainData, ULONG plainSize, BYTE* sessionKey) override;
	void CloseConnector() override;

	BYTE* RecvData() override;
	int RecvSize() override;
	void RecvClear() override;

	static void* operator new(size_t sz);
	static void operator delete(void* p) noexcept;

private:
	BOOL InitializeBof();
	BOOL SendPayload(BYTE* payload, ULONG payloadSize, BYTE* sessionKey, BOOL decryptResponse);
};
