package q

type Queries struct{}

func (*Queries) LockRow(id int64) ([]int64, error) { return nil, nil }
func (*Queries) ShareRow() ([]int64, error)        { return nil, nil }
func (*Queries) NextRow() ([]int64, error)         { return nil, nil }
func (*Queries) RemoveRow() ([]int64, error)       { return nil, nil }
func (*Queries) ReadRow() ([]int64, error)         { return nil, nil }
func (*Queries) LockWriters() error                { return nil }
