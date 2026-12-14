package cbytebuf

import (
	"sync"

	"github.com/koykov/lbpool"
)

// LBPool is a pool implementation based on lbpool.Pool.
type LBPool struct {
	Size          uint
	ReleaseFactor float32

	once sync.Once
	lbp  lbpool.Pool
}

var (
	// lbp is a default instance of LB pool for simple cases.
	// Just call cbytebuf.LBAcquire() and cbytebuf.LBRelease().
	lbp = LBPool{Size: 1000}

	_, _ = LBAcquire, LBRelease
)

// Get old byte buffer from the LB pool or create a new byte buffer.
func (p *LBPool) Get() *CByteBuf {
	p.once.Do(func() {
		p.lbp.Size = p.Size
		p.lbp.ReleaseFactor = p.ReleaseFactor
	})
	v := p.lbp.Get()
	if v != nil {
		if b, ok := v.(*CByteBuf); ok {
			metricsHandler.PoolAcquire(uint64(b.h.Cap))
			return b
		}
	}
	return &CByteBuf{}
}

// Put byte buffer back to the LB pool.
//
// Using data returned from the buffer after putting is unsafe.
func (p *LBPool) Put(b *CByteBuf) {
	if b.h.Data == 0 {
		return
	}
	p.once.Do(func() {
		p.lbp.Size = p.Size
		p.lbp.ReleaseFactor = p.ReleaseFactor
	})
	size := b.h.Cap
	b.ResetLen()
	if p.lbp.Put(b) {
		metricsHandler.PoolRelease(uint64(size))
	}
}

// LBAcquire gets byte buffer from default LB pool instance.
func LBAcquire() *CByteBuf {
	return lbp.Get()
}

// LBRelease puts byte buffer back to default LB pool instance.
func LBRelease(b *CByteBuf) {
	lbp.Put(b)
}
