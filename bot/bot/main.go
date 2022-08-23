package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	mapset "github.com/deckarep/golang-set/v2"
	"github.com/google/uuid"
	"github.com/philippseith/signalr"
	log "github.com/sirupsen/logrus"
	"nhooyr.io/websocket"

	kitlog "github.com/go-kit/log"
	"github.com/go-kit/log/level"
)

const DEFAULT_NICKNAME = "BotTheBuildr"

type CommandPayload struct {
	PlayerID string   `json:"playerId"`
	Actions  []Action `json:"actions"`
}

type Receiver struct {
	signalr.Hub

	states chan map[string]interface{}
	env    *Environment
}

func (r *Receiver) Registered(botID string) {
	log.Infof("successfully registered as %s", botID)
	r.env.bot.id = botID
}

func (r *Receiver) ReceiveConfigValues(rawConfig json.RawMessage) {
	log.Info("received game config")
	// parse the raw config
	parseConfig(r.env.config, rawConfig)
}

func (r *Receiver) ReceiveBotState(rawState map[string]interface{}) {
	// read the tick this update was sent
	tick := int(rawState["world"].(map[string]interface{})["currentTick"].(float64))
	// add the tick to the set of received ticks
	r.env.received.Add(tick)

	r.states <- rawState
}

func (r *Receiver) ReceiveGameComplete(rawMsg json.RawMessage) {
	// unqoute the string (engine is sending an escaped json string)
	unq, err := strconv.Unquote(string(rawMsg))
	if err != nil {
		log.Error("something went wrong unquoting game complete data")
		return
	}

	// unmarshall the unquoted string
	raw := make(map[string]interface{})
	err = json.Unmarshal([]byte(unq), &raw)
	if err != nil {
		log.Error("something went wrong parsing game complete data")
		return
	}

	// sort the players by their placement
	players := raw["Players"].([]interface{})
	sort.Slice(players, func(i, j int) bool {
		pi := int(players[i].(map[string]interface{})["Placement"].(float64))
		pj := int(players[j].(map[string]interface{})["Placement"].(float64))

		return pi < pj
	})

	// format the data
	info := []string{"bot placements:", "---"}

	for _, _bot := range players {
		bot := _bot.(map[string]interface{})

		lines := []string{
			fmt.Sprintf("name: (%v) %v", bot["Placement"], bot["Nickname"]),
			fmt.Sprintf("id: %v", bot["Id"]),
			fmt.Sprintf("score: %v", int(bot["Score"].(float64))),
			fmt.Sprintf("points: %v", bot["MatchPoints"]),
			"---",
		}

		if bot["Id"].(string) == r.env.bot.id {
			lines[0] = lines[0] + " (this bot)"
		}

		info = append(info, lines...)
	}

	log.Info(strings.Join(info, "\n"))
}

func (r *Receiver) Disconnect(rawState json.RawMessage) {
	// runner is requesting us to disconnect, close the states channel to
	// indicate to the main loop that we're done
	log.Info("runner requested disconnect")
	close(r.states)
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
	runner := strings.TrimPrefix(os.Getenv("RUNNER_IPV4"), "http://")
	if runner == "" {
		runner = "localhost"
	}

	runner = fmt.Sprintf("ws://%s:5000/runnerhub", runner)

	log.Infof("attempting to connect to %s", runner)

	// attempt to connect to the runner
	var conn *websocket.Conn
	for conn == nil {
		// create new timeout context
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()

		// attempt to make the connection
		ws, _, err := websocket.Dial(ctx, runner, nil)

		if err != nil {
			log.Warning("runner not ready to accept connections yet")
			time.Sleep(time.Second)
			continue
		}

		// connection was successful, break out and set up a signalr client
		conn = ws
	}

	// increase the max websocket read size
	conn.SetReadLimit(1 << 32)

	// set up the environment
	env := Environment{}
	env.config = &Config{}
	env.profiler = newProfiler(&env)
	env.bot = newBot(&env)

	env.received = mapset.NewSet[int]()
	env.covered = mapset.NewSet[int]()

	// raw states will be sent on this channel
	states := make(chan map[string]interface{})

	// set up the signalr client
	receiver := Receiver{
		env:    &env,
		states: states,
	}

	ctx := context.Background()

	// convert the websocket to a net.Conn struct so that it's compatible with
	// the signalr library
	netCon := websocket.NetConn(ctx, conn, websocket.MessageText)

	client, err := signalr.NewClient(
		ctx,
		signalr.WithConnection(signalr.NewNetConnection(ctx, netCon)),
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

	// flag keeping track of whether the game is still active
	active := true
	// raw state updates will be read into this
	var rawState map[string]interface{}

	// check if we should be printing a heartbeat
	heartbeat := os.Getenv("HEARTBEAT") != ""
	ticker := 0

	for active {
		select {
		case rawState, active = <-states:
			if active {
				// read the tick before attempting to parse and process the state
				tick := int(rawState["world"].(map[string]interface{})["currentTick"].(float64))

				// check if this tick has already been covered, if so it means
				// we missed the tick. don't attempt to process it.
				if env.covered.Contains(tick) {
					log.Warningf("t%v: tick skipped", tick)
					continue
				}

				// parse the raw state
				state := parseState(&env, rawState)

				log.Tracef("t%v: processing", state.tick)

				// calculate actions to take
				env.bot.updateState(&state)
				actions := env.bot.getActions()

				// indicate to the profiler the loop is done
				env.profiler.done()

				if len(actions) > 0 {
					// count number of each type of action
					count := make(map[string]int)
					for _, action := range actions {
						count[action.Type.String()] += action.Units
					}

					log.Debugf("t%v: sending %v", state.tick, fmt.Sprintf("%v", count)[3:])

					ir := <-client.Invoke("SendPlayerCommand", CommandPayload{
						PlayerID: env.bot.id,
						Actions:  actions,
					})

					if ir.Error != nil {
						log.Warningf("error sending action, error: %v", ir.Error)
					}
				}

				// print out heartbeat
				if heartbeat && (state.tick/100) != ticker {
					log.Infof(
						"t%v: HB population=%v rsc=%+v",
						state.tick,
						state.population,
						state.rsc,
					)
					// print profiling stats
					env.profiler.printStats()
				}
				ticker = state.tick / 100

				// using clone so that the read is sync'ed
				env.covered = env.received.Clone()
			}

		case <-time.After(1 * time.Second):
			// timeout, check if the client is still active
			log.Trace("waiting for state timed out")

			if active = client.State() != signalr.ClientClosed; !active {
				log.Warning("hub unexpectedly disconnected")
			}
		}
	}

	// print profiling stats
	env.profiler.printStats()
	// export tracking data
	env.bot.exportTrackers()

	log.Info("finished playing, have a nice day")
}
