package victoria

import "github.com/koykov/vmchain"

type Writer interface {
	PoolAcquire(cap uint64)
	PoolRelease(cap uint64)
}

// writer implement cbytebuf.MetricsWriter interface.
type writer struct{}

func NewWriter() Writer {
	m := &writer{}
	return m
}

func (m writer) PoolAcquire(cap uint64) {
	vmchain.Counter("cbytebuf_acq").Add(1)
	vmchain.Gauge("cbytebuf_pool", nil).Add(-1)
	vmchain.Gauge("cbytebuf_pool_mem", nil).Add(-float64(cap))
}

func (m writer) PoolRelease(cap uint64) {
	vmchain.Counter("cbytebuf_rel").Add(1)
	vmchain.Gauge("cbytebuf_pool", nil).Add(1)
	vmchain.Gauge("cbytebuf_pool_mem", nil).Add(float64(cap))
}
