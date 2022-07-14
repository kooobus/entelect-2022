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

var states = make(chan State)

var config = Config{}
var bot = Bot{}

type receiver struct {
	signalr.Receiver
}

func (c *receiver) Receive(msg string) {
	fmt.Println(msg)
}

func (c *receiver) Registered(bot_id string) {
	log.Infof("successfully registered as %s", bot_id)
	bot.id = bot_id
}

func (c *receiver) ReceiveConfigValues(rawConfig json.RawMessage) {
	log.Info("received game config")
	parseConfig(&config, rawConfig)
	log.Debug("game config successfully parsed")
}

func (c *receiver) ReceiveBotState(rawState json.RawMessage) {
	state := State{}
	parseState(&state, rawState)
	log.Debugf("t:%v state parsed", state.tick)
	states <- state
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

	// set up the signalr client
	sr_logger := kitlog.NewLogfmtLogger(os.Stderr)
	sr_logger = level.NewFilter(sr_logger, level.AllowInfo())

	client, err := signalr.NewClient(
		ctx,
		signalr.WithConnection(conn),
		signalr.WithReceiver(&receiver{}),
		signalr.Logger(sr_logger, false),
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

	for state := range states {
		log.Tracef("t:%v processing", state.tick)
	}
}
