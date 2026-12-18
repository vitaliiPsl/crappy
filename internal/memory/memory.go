package memory

import (
	"context"
	"fmt"
	"log"

	"github.com/vitaliipsl/crappy-memory/index/bm25"
	corememory "github.com/vitaliipsl/crappy-memory/memory"
	jsonstore "github.com/vitaliipsl/crappy-memory/storage/json"
)

func Open(ctx context.Context, config Config) (*corememory.Memory, error) {
	store, err := jsonstore.New(config.Path)
	if err != nil {
		return nil, fmt.Errorf("open memory storage: %w", err)
	}

	lexical, err := openLexicalIndex(ctx, store)
	if err != nil {
		return nil, err
	}

	onIndexError := func(_ context.Context, err error) {
		log.Printf("memory indexing: %v", err)
	}

	return corememory.New(store,
		corememory.WithIndexer(lexical, onIndexError),
		corememory.WithRetriever(lexical),
	), nil
}

func openLexicalIndex(ctx context.Context, store corememory.Store) (*bm25.Index, error) {
	index, err := bm25.New(corememory.Items(ctx, store))
	if err != nil {
		return nil, fmt.Errorf("initialize memory text index: %w", err)
	}

	return index, nil
}
