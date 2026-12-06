package spots

import (
	"context"
	"fmt"
	"log"
	"sync/atomic"

	"golang.org/x/sync/errgroup"

	"photospots/internal/label"
	"photospots/internal/model"
	"photospots/internal/store"
)

// Namer gives a spot a readable name. label.Claude implements it.
type Namer interface {
	// CacheKey changes whenever the name could change: different input,
	// model or prompt.
	CacheKey(label.Spot) string
	Name(context.Context, label.Spot) (string, error)
}

// NameSummary is what Name did: of Spots, how many reused a cached name,
// got a new name, or kept their title-based label after an error.
type NameSummary struct {
	Spots, Cached, Named, Failed int
}

// Parallel requests to the namer.
const nameWorkers = 4

// nameTask is one spot to name: its id, what the namer is shown, and the
// cache key for that input.
type nameTask struct {
	id  int
	in  label.Spot
	key string
}

// Name replaces the title-based labels of the region's spots (set by Build)
// with names from n. Spots whose input is unchanged since an earlier run
// reuse the cached name without calling n. A spot that can't be named keeps
// its title-based label. The returned error means naming stopped early,
// e.g. no credentials; spots named before that keep their names.
func Name(ctx context.Context, st *store.Store, region model.Region, n Namer) (NameSummary, error) {
	tasks, err := loadNameTasks(ctx, st, region, n)
	if err != nil {
		return NameSummary{}, err
	}
	sum := NameSummary{Spots: len(tasks)}
	missing, err := applyCachedNames(ctx, st, tasks)
	sum.Cached = len(tasks) - len(missing)
	if err != nil {
		return sum, err
	}
	sum.Named, sum.Failed, err = nameMissing(ctx, st, n, missing)
	return sum, err
}

// nameMissing asks n for each task's name and saves it. The first call runs
// alone: if it fails (no credentials, no network), naming stops instead of
// failing every spot the same way.
func nameMissing(ctx context.Context, st *store.Store, n Namer, tasks []nameTask) (named, failed int, err error) {
	if len(tasks) == 0 {
		return 0, 0, nil
	}
	first := tasks[0]
	name, err := n.Name(ctx, first.in)
	if err != nil {
		return 0, len(tasks), fmt.Errorf("naming spot %d: %w", first.id, err)
	}
	if err := saveName(ctx, st, first, name); err != nil {
		return 0, 0, err
	}
	named, failed, err = nameConcurrently(ctx, st, n, tasks[1:])
	return named + 1, failed, err
}

// nameConcurrently names tasks nameWorkers at a time. A spot that fails is
// logged and counted, and keeps its title-based label.
func nameConcurrently(ctx context.Context, st *store.Store, n Namer, tasks []nameTask) (named, failed int, err error) {
	var nNamed, nFailed atomic.Int64
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(nameWorkers)
	for _, t := range tasks {
		g.Go(func() error {
			name, err := n.Name(gctx, t.in)
			if err != nil {
				if gctx.Err() != nil {
					return gctx.Err()
				}
				log.Printf("names: spot %d keeps its title-based label: %v", t.id, err)
				nFailed.Add(1)
				return nil
			}
			if err := saveName(gctx, st, t, name); err != nil {
				return err
			}
			nNamed.Add(1)
			return nil
		})
	}
	err = g.Wait()
	return int(nNamed.Load()), int(nFailed.Load()), err
}
