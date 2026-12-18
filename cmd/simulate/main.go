// Command simulate fills a local Drift server with scripted guests, so a
// person testing in a browser meets every chat state from both sides:
// knocks in and out, replies, declines, the reveal ladder, reloads and
// people leaving and coming back. Bots also send images of many types and
// sizes (images.go), now and then a file the server must refuse, and
// members (-members) set a profile photo that shows after "get closer".
// Every refusal the server sends a bot is logged; an unexpected one is a
// bug worth reading.
//
//	go run ./cmd/simulate -bots 6 -members 2 -target "Your Name"
//
// With -sneha-model one more guest joins: Sneha, whose private replies a
// language model on this machine writes, so a chat with her reads like one
// with a person and not like the scripted lines. She is a test tool like
// the rest: run her against your own server, never the live site. Start
// the model first (mlx-lm, Apple Silicon only):
//
//	mlx_lm.server --model mlx-community/dolphin3.0-llama3.2-3B-4Bit \
//	  --adapter-path path/to/sneha_bot/best_dolphin3b_v2 --port 8081
//	go run ./cmd/simulate -bots 0 -sneha-model http://127.0.0.1:8081
//
// With -sneha-hermes a second Sneha joins, named Sneha_H: the same person
// played by the larger Hermes-4-14B model (about 10 GB of memory) from
// written rules and examples, with no adapter.
//
//	mlx_lm.server --model divinetribe/Hermes-4-14B-abliterated-4bit-mlx --port 8083
//	go run ./cmd/simulate -bots 0 -sneha-hermes http://127.0.0.1:8083
//
// With -model the scripted guests talk too: they still knock, decline,
// reload and send pictures by the dice, but a model writes everything
// they say (room lines, knocks and private replies), each in the voice of
// its own card. Give it a second
// model server started without --adapter-path: the adapter is Sneha's, and
// with it every guest would answer as her.
//
//	mlx_lm.server --model mlx-community/dolphin3.0-llama3.2-3B-4Bit --port 8082
//	go run ./cmd/simulate -bots 6 -model http://127.0.0.1:8082
//
// What the models are told is in prompts.yaml, in plain English: how a
// text message reads, each guest's personality, and Sneha's prompts.
// Change the words there and run again. A guest asked whether it is a bot
// says yes.
package main

import (
	"context"
	"crypto/rand"
	"flag"
	"log/slog"
	mathrand "math/rand/v2"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"
)

func main() {
	server := flag.String("url", "http://localhost:8080", "server to fill")
	bots := flag.Int("bots", 6, "how many guests to run (the server allows 5 sign-ups per 10 minutes per network; see -own-addresses)")
	members := flag.Int("members", 0, "how many of the bots join as members with a profile photo")
	target := flag.String("target", "", "name of the person testing; bots knock on them")
	runFor := flag.Duration("for", 15*time.Minute, "how long to run")
	pace := flag.Duration("pace", 6*time.Second, "average gap between a bot's own moves")
	names := flag.String("names", "", "comma-separated personas to run first (members are the first ones); a member's name stays taken after its run")
	snehaModel := flag.String("sneha-model", "", "address of a local model server (mlx_lm.server) with Sneha's adapter, such as http://127.0.0.1:8081; when set, Sneha joins and the model writes her private replies")
	hermesModel := flag.String("sneha-hermes", "", "address of a local model server running Hermes-4-14B with no adapter, such as http://127.0.0.1:8083; when set, Sneha_H joins: Sneha played from written rules and examples")
	ownAddresses := flag.Bool("own-addresses", false, "sign each guest up from its own made-up address, so a run larger than the sign-up limit (5 per 10 minutes per network) fits; only a local server started with BEHIND_PROXY=true believes it")
	botModels := flag.String("model", "", "address of a local model server without an adapter, such as http://127.0.0.1:8082; when set, it writes everything the scripted bots say in place of their fixed lines. Several, comma separated, share the bots out evenly, to compare models side by side")
	flag.Parse()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if *bots < 0 || *bots > len(personas) || *members < 0 || *members > *bots {
		slog.Error("bots or members out of range", "bots", *bots, "max", len(personas), "members", *members)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *runFor)
	defer cancel()

	good, bad := split(newCorpus())
	cfg := config{server: *server, ownAddresses: *ownAddresses, target: *target, pace: *pace, good: good, bad: bad, runTag: strings.ToLower(rand.Text()[:6])}
	tally := newTally()
	var named []string
	if *names != "" {
		named = strings.Split(*names, ",")
	}
	picks, err := castOf(named, *bots, mathrand.Perm(len(personas)))
	if err != nil {
		slog.Error("bad -names", "err", err)
		os.Exit(2)
	}
	voices := voicesOf(*botModels)
	slog.Info("simulation started", "bots", *bots, "sneha", *snehaModel != "", "sneha_hermes", *hermesModel != "", "models", len(voices), "members", *members, "run", cfg.runTag, "target", *target, "for", *runFor)

	var wg sync.WaitGroup
	for i, p := range picks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Staggered arrivals look like a room filling up, and keep the
			// sign-up limiter from seeing a burst.
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(i) * 1500 * time.Millisecond):
			}
			photo := -1 // a guest
			if i < *members {
				photo = i
			}
			pt := part{persona: personas[p], mind: scripted, photo: photo}
			if len(voices) > 0 {
				pt.mind, pt.voice = talking, voices[i%len(voices)]
			}
			runBot(ctx, cfg, pt, tally, uint64(i))
		}()
	}
	for i, v := range []struct {
		persona persona
		model   string
	}{{sneha, *snehaModel}, {snehaByRules, *hermesModel}} {
		if v.model == "" {
			continue
		}
		pt := part{persona: v.persona, mind: voiced, voice: newVoice(v.model), photo: -1}
		wg.Go(func() { runBot(ctx, cfg, pt, tally, uint64(len(picks)+i)) })
	}
	wg.Wait()
	tally.log()
}

// voicesOf is a client for each model server in a comma-separated list.
func voicesOf(servers string) []*voice {
	var voices []*voice
	for server := range strings.SplitSeq(servers, ",") {
		if server = strings.TrimSpace(server); server != "" {
			voices = append(voices, newVoice(server))
		}
	}
	return voices
}

func runBot(ctx context.Context, cfg config, pt part, t *tally, seed uint64) {
	b, err := newBot(ctx, cfg, pt, t, seed)
	if err != nil {
		slog.Error("bot could not start", "bot", pt.persona.Name, "err", err)
		return
	}
	b.run(ctx)
}
