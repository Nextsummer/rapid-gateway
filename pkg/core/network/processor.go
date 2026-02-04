package network

type Processor interface {
	Process(*HttpRequestWrapper)

	Start()

	Shutdown()
}
