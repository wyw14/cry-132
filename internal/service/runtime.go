package service

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/wyw14/cry-132/internal/capstan"
	"github.com/wyw14/cry-132/internal/coating"
	"github.com/wyw14/cry-132/internal/cure"
	"github.com/wyw14/cry-132/internal/diameter"
	"github.com/wyw14/cry-132/internal/draw"
	"github.com/wyw14/cry-132/internal/furnace"
	"github.com/wyw14/cry-132/internal/journal"
	"github.com/wyw14/cry-132/internal/model"
	"github.com/wyw14/cry-132/internal/preform"
	"github.com/wyw14/cry-132/internal/quality"
	"github.com/wyw14/cry-132/internal/run"
	"github.com/wyw14/cry-132/internal/spool"
)

type Config struct {
	DataDirectory      string
	FurnaceDeviceID    string
	LoaderTravelTime   time.Duration
	DiameterPolicy     diameter.Policy
	IndependentSources int
	SpoolAxes          []string
	Now                func() time.Time
}

type Runtime struct {
	mu         sync.Mutex
	store      *journal.Store
	runs       *run.Manager
	preforms   *preform.Coordinator
	loader     *preform.SimulatedLoader
	furnace    *furnace.Controller
	capstan    *capstan.Controller
	diameter   *diameter.Coordinator
	coating    *coating.Sequence
	quality    *quality.Evaluator
	cure       *cure.Coordinator
	traceStore *cure.JournalTraceStore
	spool      *spool.Coordinator
	proofStore *spool.JournalProofStore
	draw       *draw.Coordinator
	operations map[string]model.Operation
	incidents  map[string]model.Incident
	contexts   map[string]context.CancelFunc
	now        func() time.Time
	travelTime time.Duration
}

func DefaultConfig(dataDirectory string) Config {
	return Config{
		DataDirectory:      dataDirectory,
		FurnaceDeviceID:    "draw-furnace-1",
		LoaderTravelTime:   10 * time.Millisecond,
		IndependentSources: 2,
		SpoolAxes:          []string{"spool-a", "spool-b"},
		Now:                time.Now,
		DiameterPolicy: diameter.Policy{
			Nominal:          125,
			Tolerance:        0.7,
			RequiredDuration: 5 * time.Minute,
			MaximumGap:       15 * time.Second,
			MinimumSamples:   3,
		},
	}
}

func Open(config Config) (*Runtime, error) {
	if config.DataDirectory == "" {
		return nil, errors.New("service data directory is empty")
	}
	if config.Now == nil {
		config.Now = time.Now
	}
	store, err := journal.Open(filepath.Join(config.DataDirectory, "journal"))
	if err != nil {
		return nil, err
	}
	runs := run.NewManager(store, config.Now)
	preforms := preform.NewCoordinator(config.Now)
	loader := preform.NewSimulatedLoader()
	furnaceController, err := furnace.NewController(config.FurnaceDeviceID, config.Now)
	if err != nil {
		return nil, err
	}
	capstanController := capstan.NewController(config.Now)
	diameterCoordinator, err := diameter.NewCoordinator(config.DiameterPolicy)
	if err != nil {
		return nil, err
	}
	coatingSequence := coating.NewSequence(config.Now)
	qualityEvaluator, err := quality.NewEvaluator(config.IndependentSources, config.Now)
	if err != nil {
		return nil, err
	}
	traceStore, err := cure.NewJournalTraceStore(store)
	if err != nil {
		return nil, err
	}
	cureCoordinator, err := cure.NewCoordinator(cure.NewAccumulator(), traceStore, qualityEvaluator)
	if err != nil {
		return nil, err
	}
	hardware, err := spool.NewHardware(config.SpoolAxes, config.Now)
	if err != nil {
		return nil, err
	}
	proofStore, err := spool.NewJournalProofStore(store)
	if err != nil {
		return nil, err
	}
	spoolCoordinator, err := spool.NewCoordinator(hardware, runs, proofStore, config.Now)
	if err != nil {
		return nil, err
	}
	drawCoordinator, err := draw.NewCoordinator(furnaceController, capstanController, config.Now)
	if err != nil {
		return nil, err
	}
	// Wire the traction-wheel and diameter-loop status ports into the spool
	// changeover so the handover proof records the actual status of both.
	spoolCoordinator.SetCapstanStatus(&capstanStatusPort{capstan: capstanController})
	spoolCoordinator.SetDiameterLoop(&diameterLoopPort{diameter: diameterCoordinator})
	runtime := &Runtime{
		store:      store,
		runs:       runs,
		preforms:   preforms,
		loader:     loader,
		furnace:    furnaceController,
		capstan:    capstanController,
		diameter:   diameterCoordinator,
		coating:    coatingSequence,
		quality:    qualityEvaluator,
		cure:       cureCoordinator,
		traceStore: traceStore,
		spool:      spoolCoordinator,
		proofStore: proofStore,
		draw:       drawCoordinator,
		operations: make(map[string]model.Operation),
		incidents:  make(map[string]model.Incident),
		contexts:   make(map[string]context.CancelFunc),
		now:        config.Now,
		travelTime: config.LoaderTravelTime,
	}
	if err := runtime.Restore(); err != nil {
		return nil, fmt.Errorf("restore service runtime: %w", err)
	}
	return runtime, nil
}

func (r *Runtime) Store() *journal.Store {
	return r.store
}
