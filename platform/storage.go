// 统一 SQLite 持久化底座接口与安全行值转换，由 service-storage 实现、各子组件消费。

package platform

import (
	"context"
	"strconv"
)

// SQLStatement 表示事务内的单条参数化 SQL 语句。
type SQLStatement struct {
	SQL  string
	Args []any
}

// SQLRows 表示查询返回的列名与行数据。
type SQLRows struct {
	Columns []string
	Values  [][]any
}

// SQLStore 抽象宿主单库 storage.db 的全部持久化访问面（无 mygo/plugins/sqlite 静态依赖）。
type SQLStore interface {
	Query(ctx context.Context, sql string, args ...any) (SQLRows, error)
	Execute(ctx context.Context, sql string, args ...any) (int64, error)
	Transaction(ctx context.Context, statements []SQLStatement) error
	KVGet(ctx context.Context, key string) (string, bool, error)
	KVSet(ctx context.Context, key, value string) error
	KVDelete(ctx context.Context, key string) error
	SizeBytes() int64
	Vacuum(ctx context.Context) error
	Close() error
}

// SQLString 安全提取字符串列值。
func SQLString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return ""
	}
}

// SQLInt64 安全提取整数列值。
func SQLInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	default:
		return 0
	}
}

// SQLBool 安全提取布尔/整型标志列值。
func SQLBool(v any) bool {
	return SQLInt64(v) != 0
}
