package memory_test

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/kaleb-white/letthemknow/message-server/stores/memory"
)

var c memory.StringCache = memory.StringCache{}

func TestStringCacheInit(t *testing.T) {
	timeout := time.Now().Add(time.Duration(2) * time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), timeout)
	defer cancel()
	err := c.Init(ctx, func(_ string) string { return "" })
	if ctx.Err() != nil {
		t.Errorf("String cache init timed out, ctx err: %s", ctx.Err().Error())
	}
	if err != nil {
		t.Errorf("String cache init timed out, err: %s", err.Error())
	}
}

func TestStringCacheSetGetVal(t *testing.T) {
	timeout := time.Now().Add(time.Duration(2) * time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), timeout)
	defer cancel()

	err := c.Set(ctx, "abc", "def")
	if ctx.Err() != nil {
		t.Errorf("String cache set timed out, ctx err: %s", ctx.Err().Error())
	}
	if err != nil {
		t.Errorf("String cache set timed out, err: %s", err.Error())
	}

	cancel()
	ctx, cancel = context.WithDeadline(context.Background(), timeout)
	res, _, err := c.Get(ctx, "abc")
	defer cancel()

	if ctx.Err() != nil {
		t.Errorf("String cache get timed out, ctx err: %s", ctx.Err().Error())
	}
	if err != nil {
		t.Errorf("String cache get timed out, err: %s", err.Error())
	}
	if res != "def" {
		t.Errorf("String cache get failed, expected def got %s", res)
	}
}

func printMemStats(m *runtime.MemStats) {
	fmt.Printf("Total alloc: %d\n", m.TotalAlloc)
	fmt.Printf("Heap alloc: %d\n", m.HeapAlloc)
	fmt.Printf("Stack in use: %d\n", m.StackInuse)
	fmt.Printf("Heap objects: %d\n", m.HeapObjects)
	fmt.Printf("Mcache in use: %d\n", m.MCacheInuse)
	fmt.Printf("Mspan in use: %d\n\n", m.MSpanInuse)
}

func TestStringCacheRecreatesItself(t *testing.T) {
	m := &runtime.MemStats{}

	runtime.ReadMemStats(m)
	printMemStats(m)

	c := memory.StringCache{}
	getenv := func(_ string) string {
		// Reset after 4s
		return "4000"
	}
	c.Init(context.Background(), getenv)

	for i := range 1_000_000 {
		c.Set(context.Background(), strconv.Itoa(i), strconv.Itoa(i))
	}

	runtime.ReadMemStats(m)
	afterSet := m.Alloc
	printMemStats(m)

	for i := range 1_000_000 {
		c.Delete(context.Background(), strconv.Itoa(i))
	}

	runtime.GC()

	runtime.ReadMemStats(m)
	afterDelete := m.Alloc
	printMemStats(m)

	if afterDelete >= afterSet {
		t.Errorf("Delete did not reduce allocation, wanted <%d, got %d", afterSet, afterDelete)
	}

	time.Sleep(time.Duration(4) * time.Second)

	runtime.GC()

	runtime.ReadMemStats(m)
	afterMapRecreate := m.Alloc

	if afterDelete >= afterSet {
		t.Errorf("Map recreate did not reduce allocation, wanted <%d, got %d", afterDelete, afterMapRecreate)
	}
	printMemStats(m)
}
