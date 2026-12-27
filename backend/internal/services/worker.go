package services

import "log"

type JobFunc func()

type JobQueue struct {
	ch chan JobFunc
}

func NewJobQueue(workers, buffer int) *JobQueue {
	if workers <= 0 {
		workers = 2
	}
	if buffer <= 0 {
		buffer = 64
	}
	q := &JobQueue{ch: make(chan JobFunc, buffer)}
	for i := 0; i < workers; i++ {
		go func() {
			for fn := range q.ch {
				runSafe(fn)
			}
		}()
	}
	return q
}

func (q *JobQueue) Enqueue(fn JobFunc) {
	go func() {
		q.ch <- fn
	}()
}

func runSafe(fn JobFunc) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("background job panicked: %v", r)
		}
	}()
	fn()
}
