package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/philippseith/signalr"
	log "github.com/sirupsen/logrus"

	kitlog "github.com/go-kit/log"
	"github.com/go-kit/log/level"
)

const DEFAULT_NICKNAME = "BotTheBuildr"

type Receiver struct {
	signalr.Receiver

	states chan json.RawMessage
	env    *Environment
}

func (r *Receiver) Registered(botID string) {
	log.Infof("successfully registered as %s", botID)
	r.env.bot.id = botID
}

func (r *Receiver) ReceiveConfigValues(rawConfig json.RawMessage) {
	log.Info("received game config")
	parseConfig(&r.env.config, rawConfig)
}

func (r *Receiver) ReceiveBotState(rawState json.RawMessage) {
	r.states <- rawState
}

func init() {
	// set the logging level
	switch os.Getenv("LOGLEVEL") {
	case "TRACE":
		log.SetLevel(log.TraceLevel)
	case "DEBUG":
		log.SetLevel(log.DebugLevel)
	default:
		log.SetLevel(log.InfoLevel)
	}
}

func main() {
	// get build info
	build := os.Getenv("BUILD")
	if build != "" {
		log.Infof("running as build %s", build)
	} else {
		log.Warning("no build info found")
	}

	// get nickname
	nickname := os.Getenv("NAME")
	if nickname == "" {
		nickname = DEFAULT_NICKNAME
	}

	log.Infof("using nickname %s", nickname)

	// get the runner url
	runner := os.Getenv("RUNNER_IPV4")
	if runner == "" {
		runner = "localhost"
	}

	runner = fmt.Sprintf("http://%s:5000/runnerhub", runner)

	log.Infof("attempting to connect to %s", runner)

	// attempt to connect to the runner
	ctx := context.TODO()

	var conn signalr.Connection

	for {
		create_ctx, _ := context.WithTimeout(ctx, 2*time.Second)
		var err error

		conn, err = signalr.NewHTTPConnection(create_ctx, runner)

		if err != nil {
			log.Warning("runner not ready to accept connections yet")
			time.Sleep(time.Second)
			continue
		}

		break
	}

	// set up the environment
	env := Environment{}
	env.profiler.init(&env)

	states := make(chan json.RawMessage)

	// set up the signalr client
	receiver := Receiver{
		env:    &env,
		states: states,
	}

	client, err := signalr.NewClient(
		ctx,
		signalr.WithConnection(conn),
		signalr.WithReceiver(&receiver),
		signalr.Logger(
			level.NewFilter(kitlog.NewLogfmtLogger(os.Stderr), level.AllowInfo()),
			false,
		),
	)

	if err != nil {
		log.Fatal(err)
	}

	client.Start()

	// wait for runner to get ready to register
	time.Sleep(time.Second)

	// attempt to register with the runner
	token := os.Getenv("REGISTRATION_TOKEN")
	if token == "" {
		token = uuid.New().String()
	}

	log.Infof("attempting to register using token %s", token)
	client.Invoke("Register", token, nickname)

	for rawState := range states {
		// parse the raw state
		state := parseState(&env, rawState)
		log.Debugf("t:%v processing", state.tick)

		// indicate to the profiler the loop is done
		env.profiler.done()
	}
}
