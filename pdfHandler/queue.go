package pdfHandler

import "fmt"

// GenerationQueue runs jobs in arrival order on a fixed number of workers.
// A job that finds every worker busy waits in the queue; a job that finds the queue full is not accepted.
type GenerationQueue struct {
	jobs chan func()
}

// StartGenerationQueue starts workers that run the jobs of a queue in which up to size jobs wait.
func StartGenerationQueue(workers int, size int) (*GenerationQueue, error) {
	if workers < 1 {
		return nil, fmt.Errorf("generation workers must be at least 1, got %d", workers)
	}
	if size < 0 {
		return nil, fmt.Errorf("generation queue size must not be negative, got %d", size)
	}

	queue := &GenerationQueue{jobs: make(chan func(), size)}
	for range workers {
		go queue.work()
	}

	return queue, nil
}

func (q *GenerationQueue) work() {
	for job := range q.jobs {
		job()
	}
}

// tryAdd puts job at the end of the queue. It returns false at once, without adding the job, when the queue is full.
func (q *GenerationQueue) tryAdd(job func()) bool {
	select {
	case q.jobs <- job:
		return true
	default:
		return false
	}
}
