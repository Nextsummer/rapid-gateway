package context

import (
	"errors"
	"net/http"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

type ProcessStatus int

const (
	Running    ProcessStatus = -1
	Written    ProcessStatus = 0
	Completed  ProcessStatus = 1
	Terminated ProcessStatus = 2
)

type Context interface {
	Runned()

	IsRunning()

	GetProtocol() string

	GetRequest() any

	GetResponse() any

	SetResponse(any)

	SetError(error)

	GetError() error

	GetResponseWriter() http.ResponseWriter
}

type BasicContext struct {
	protocol       string
	responseWriter *http.ResponseWriter
	keepAlive      bool
	status         int
	err            error
	SRTime         int64
	SSTime         int64
	RSTime         int64
	RRTime         int64
	Context
}

func NewBasicContext(protocol string, responseWriter *http.ResponseWriter) *BasicContext {
	return &BasicContext{
		protocol:       protocol,
		responseWriter: responseWriter,
	}
}

func (b *BasicContext) GetProtocol() string {
	return b.protocol
}

type RapidContext struct {
	Request *model.RapidRequest
	*BasicContext
}

func NewRapidContext(protocol string, responseWriter *http.ResponseWriter, request *model.RapidRequest) *RapidContext {
	r := &RapidContext{
		Request: request,
	}
	r.BasicContext = NewBasicContext(protocol, responseWriter)
	return r
}

type RapidContextBuilder struct {
	protocol       string
	responseWriter *http.ResponseWriter
	request        *model.RapidRequest
}

func (r *RapidContextBuilder) setProtocol(protocol string) *RapidContextBuilder {
	r.protocol = protocol
	return r
}

func (r *RapidContextBuilder) SetResponseWriter(responseWriter *http.ResponseWriter) *RapidContextBuilder {
	r.responseWriter = responseWriter
	return r
}

func (r *RapidContextBuilder) SetRequest(request *model.RapidRequest) *RapidContextBuilder {
	r.request = request
	return r
}

func (r *RapidContextBuilder) Build() (*RapidContext, error) {
	if len(r.protocol) == 0 {
		return nil, errors.New("protocol cannot be empty")
	}
	return NewRapidContext(r.protocol, r.responseWriter, r.request), nil
}
