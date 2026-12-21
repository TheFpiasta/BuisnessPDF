package pdfHandler

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// waitTimeout bounds every wait for a job; a correct queue reaches each state within milliseconds.
const waitTimeout = 5 * time.Second

// newTestQueue starts a queue for the test or fails it.
func newTestQueue(t *testing.T, workers int, size int) *GenerationQueue {
	t.Helper()

	queue, err := StartGenerationQueue(workers, size)
	if err != nil {
		t.Fatalf("StartGenerationQueue(%d, %d) error = %v", workers, size, err)
	}

	return queue
}

// blockWorkers adds one job per worker that holds its worker until the returned release is called,
// and waits until every worker runs one of them.
func blockWorkers(t *testing.T, queue *GenerationQueue, workers int) (release func()) {
	t.Helper()

	started := make(chan struct{})
	held := make(chan struct{})
	for range workers {
		// a small queue accepts the next job only once a worker has taken the previous one
		accepted := false
		for deadline := time.Now().Add(waitTimeout); !accepted && time.Now().Before(deadline); {
			accepted = queue.tryAdd(func() { started <- struct{}{}; <-held })
		}
		if !accepted {
			t.Fatalf("blocking job was not accepted")
		}
	}
	for range workers {
		select {
		case <-started:
		case <-time.After(waitTimeout):
			t.Fatalf("not every worker started a blocking job")
		}
	}

	var once sync.Once
	release = func() { once.Do(func() { close(held) }) }
	t.Cleanup(release)

	return release
}

func TestGenerationQueue_runsWaitingJobsInArrivalOrder(t *testing.T) {
	queue := newTestQueue(t, 1, 5)
	release := blockWorkers(t, queue, 1)

	var order []int
	finished := make(chan struct{})
	for job := 1; job <= 5; job++ {
		if !queue.tryAdd(func() {
			order = append(order, job)
			if job == 5 {
				close(finished)
			}
		}) {
			t.Fatalf("job %d was not accepted by a queue with room for 5", job)
		}
	}
	release()

	select {
	case <-finished:
	case <-time.After(waitTimeout):
		t.Fatalf("waiting jobs did not run, order so far %v", order)
	}
	if want := []int{1, 2, 3, 4, 5}; !slices.Equal(order, want) {
		t.Errorf("jobs ran in order %v, want %v", order, want)
	}
}

func TestGenerationQueue_fullQueueRejectsWithoutWaitingAndNeverRunsTheJob(t *testing.T) {
	queue := newTestQueue(t, 1, 2)
	release := blockWorkers(t, queue, 1)

	var mutex sync.Mutex
	var ran []string
	done := make(chan struct{}, 2)
	record := func(name string) func() {
		return func() {
			mutex.Lock()
			ran = append(ran, name)
			mutex.Unlock()
			done <- struct{}{}
		}
	}

	if !queue.tryAdd(record("first waiting")) || !queue.tryAdd(record("second waiting")) {
		t.Fatalf("a queue with room for 2 did not accept 2 waiting jobs")
	}
	start := time.Now()
	accepted := queue.tryAdd(record("over the size"))
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("tryAdd on a full queue took %v, want an answer without waiting", elapsed)
	}
	if accepted {
		t.Fatalf("a full queue accepted a third waiting job")
	}

	release()
	for range 2 {
		select {
		case <-done:
		case <-time.After(waitTimeout):
			t.Fatalf("accepted jobs did not run")
		}
	}
	time.Sleep(50 * time.Millisecond) // a wrongly accepted job would run now
	mutex.Lock()
	defer mutex.Unlock()
	if want := []string{"first waiting", "second waiting"}; !slices.Equal(ran, want) {
		t.Errorf("ran %v, want %v", ran, want)
	}
}

func TestGenerationQueue_runsAsManyJobsAtOnceAsItHasWorkers(t *testing.T) {
	const workers = 3
	queue := newTestQueue(t, workers, 1)
	release := blockWorkers(t, queue, workers)

	started := make(chan struct{})
	if !queue.tryAdd(func() { close(started) }) {
		t.Fatalf("the waiting job was not accepted")
	}

	select {
	case <-started:
		t.Fatalf("a fourth job started while %d workers were busy", workers)
	case <-time.After(100 * time.Millisecond):
	}

	release()
	select {
	case <-started:
	case <-time.After(waitTimeout):
		t.Fatalf("the waiting job did not start after the workers were free")
	}
}

func TestStartGenerationQueue_rejectsSettingsWithoutAWorkerOrWithANegativeSize(t *testing.T) {
	tests := []struct {
		name    string
		workers int
		size    int
		want    string
	}{
		{name: "no worker", workers: 0, size: 10, want: "generation workers must be at least 1, got 0"},
		{name: "negative workers", workers: -2, size: 10, want: "generation workers must be at least 1, got -2"},
		{name: "negative size", workers: 1, size: -1, want: "generation queue size must not be negative, got -1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			queue, err := StartGenerationQueue(tt.workers, tt.size)

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to contain %q", err, tt.want)
			}
			if queue != nil {
				t.Errorf("got a queue together with the error")
			}
		})
	}
}

func TestStartGenerationQueue_sizeZeroAcceptsOnlyWhenAWorkerIsFree(t *testing.T) {
	queue := newTestQueue(t, 1, 0)

	ran := make(chan struct{})
	accepted := false
	for deadline := time.Now().Add(waitTimeout); !accepted && time.Now().Before(deadline); {
		accepted = queue.tryAdd(func() { close(ran) })
	}
	if !accepted {
		t.Fatalf("a queue of size 0 with a free worker never accepted a job")
	}
	select {
	case <-ran:
	case <-time.After(waitTimeout):
		t.Fatalf("the accepted job did not run")
	}

	blockWorkers(t, queue, 1)
	if queue.tryAdd(func() {}) {
		t.Errorf("a queue of size 0 accepted a job while its only worker was busy")
	}
}
