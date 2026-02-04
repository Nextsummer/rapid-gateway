package lifecycle

// LifeCycle is the component lifecycle interface.
type LifeCycle interface {
	Init()

	Start()

	Shutdown()
}
