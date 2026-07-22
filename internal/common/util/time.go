package util

import "time"

// NowUnixMilli 返回当前时间的 Unix 毫秒时间戳。
func NowUnixMilli() int64 {
	return time.Now().UnixMilli()
}
