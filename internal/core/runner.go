package core

import "runtime"

// DefaultWorkers 是并行处理的默认 goroutine 数。
// 图片编解码是 CPU 密集型操作，限制并发以免大图批量转换时内存暴涨。
func DefaultWorkers() int {
	n := runtime.NumCPU()
	if n > 4 {
		n = 4
	}
	if n < 1 {
		n = 1
	}
	return n
}

// Run 并发执行任务，每完成一个任务调用一次 onOutcome。
// onOutcome 可能来自不同 goroutine，调用方须自行保证线程安全
// （UI 层用 Window.Update 把结果切换回主线程）。
// Run 阻塞直到全部任务结束，onOutcome 为 nil 时跳过回调。
func Run(jobs []Job, workers int, onOutcome func(Outcome)) {
	if workers < 1 {
		workers = DefaultWorkers()
	}
	if onOutcome == nil {
		onOutcome = func(Outcome) {}
	}

	sem := make(chan struct{}, workers)
	done := make(chan Outcome, len(jobs))
	for i := range jobs {
		go func(idx int) {
			sem <- struct{}{}
			defer func() { <-sem }()
			res, err := Convert(jobs[idx])
			o := Outcome{Index: idx, Res: res}
			if err != nil {
				o.Err = err.Error()
			}
			done <- o
		}(i)
	}
	for range jobs {
		o := <-done
		onOutcome(o)
	}
}
