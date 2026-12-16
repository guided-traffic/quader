package q

type Queries struct{}

func (*Queries) InsertPackage(string) (int64, error) { return 0, nil }

func (*Queries) NPMInsertPackage(string) (int64, error) { return 0, nil }
