// smart_grecording wraps a Steam game launch: it switches OBS to a scene named
// after the game (creating it if needed), records while the game runs, and
// stops recording when the game exits.
//
// Steam launch options:  "C:\path\to\smart_grecording.exe" %command%
package main

import (
	"bufio"
	"fmt"
	"log/slog"
	"os"

	"smart_grecording/internal/gamepath"
	"smart_grecording/internal/launcher"
	"smart_grecording/internal/obs"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})))
	if err := run(os.Args[1:]); err != nil {
		slog.Error(err.Error())
		fmt.Fprint(os.Stderr, "Press Enter to continue...")
		bufio.NewReader(os.Stdin).ReadString('\n')
		os.Exit(1)
	}
}

func run(args []string) error {
	for i, a := range args {
		slog.Info("arg", "i", i+1, "value", a)
	}
	if len(args) < 1 {
		return fmt.Errorf("expected at least 1 argument (path to game executable)")
	}

	scene, err := gamepath.GameName(args[0])
	if err != nil {
		return fmt.Errorf("could not parse game name from path %q: %w", args[0], err)
	}
	slog.Info("target scene", "name", scene)

	url := os.Getenv("SMART_GRECORDING_OBS_URL")
	if url == "" {
		url = obs.DefaultURL
	}
	c, err := obs.Connect(url, os.Getenv("SMART_GRECORDING_OBS_PASSWORD"))
	if err != nil {
		return fmt.Errorf("could not connect to OBS: %w", err)
	}
	defer c.Close()
	slog.Info("OBS websocket connection identified")

	exists, err := c.SceneExists(scene)
	if err != nil {
		return fmt.Errorf("could not check whether the scene exists: %w", err)
	}
	if !exists {
		slog.Warn("scene does not exist; creating it", "scene", scene)
		if err := c.CreateScene(scene); err != nil {
			return fmt.Errorf("could not create scene: %w", err)
		}
	}
	if err := c.SetCurrentScene(scene); err != nil {
		return fmt.Errorf("could not switch to scene %q: %w", scene, err)
	}

	switch err := c.StartRecording(); {
	case obs.IsCode(err, obs.CodeOutputRunning):
		slog.Warn("OBS is already recording; continuing")
	case err != nil:
		return fmt.Errorf("could not start recording: %w", err)
	}

	if err := launcher.Run(args); err != nil {
		_ = c.StopRecording()
		return fmt.Errorf("could not start game: %w", err)
	}

	switch err := c.StopRecording(); {
	case obs.IsCode(err, obs.CodeOutputNotRunning):
		slog.Warn("OBS was not recording anymore")
	case err != nil:
		return fmt.Errorf("could not stop recording; please stop it manually: %w", err)
	}
	return nil
}
