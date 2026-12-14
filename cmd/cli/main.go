package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/zlarosav/trackingcf-backend/internal/app"
	"github.com/zlarosav/trackingcf-backend/internal/config"
	"github.com/zlarosav/trackingcf-backend/internal/domain"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	ctx := context.Background()
	c, err := app.NewContainer(ctx, cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error connecting to PostgreSQL: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "setup":
		runSetup(ctx, c, args)
	case "user":
		runUser(ctx, c, args)
	case "tracker":
		runTracker(ctx, c, args)
	case "contests":
		runContests(ctx, c, args)
	case "avatars":
		if len(args) > 0 && args[0] == "normalize" {
			n, err := c.StreakService.NormalizeStoredAvatarURLs(ctx)
			exitIfErr(err)
			fmt.Printf("Normalized %d avatar URL(s).\n", n)
		} else {
			printUsage()
			os.Exit(1)
		}
	default:
		printUsage()
		os.Exit(1)
	}
}

func runSetup(ctx context.Context, c *app.Container, args []string) {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	usersCSV := fs.String("users", "", "Comma-separated Codeforces handles")
	_ = fs.Parse(args)

	if strings.TrimSpace(*usersCSV) == "" {
		fmt.Println("Nothing to seed. Pass --users=h1,h2 to add tracked Codeforces handles.")
		return
	}
	for _, raw := range strings.Split(*usersCSV, ",") {
		h := strings.TrimSpace(raw)
		if h == "" {
			continue
		}
		res, err := c.AdminService.CreateTrackedUser(ctx, h, domain.PlatformHandles{})
		if err != nil {
			fmt.Printf("[ERR] %s: %v\n", h, err)
			continue
		}
		fmt.Printf("[OK] %s: %d submissions, streak %d\n", res.Handle, res.NewSubmissions, res.Streak)
	}
}

func runUser(ctx context.Context, c *app.Container, args []string) {
	if len(args) < 1 {
		printUsage()
		os.Exit(1)
	}
	sub := args[0]
	fs := flag.NewFlagSet("user "+sub, flag.ExitOnError)
	handle := fs.String("handle", "", "Codeforces handle")
	newHandle := fs.String("new-handle", "", "New Codeforces handle (for rename)")
	leetcode := fs.String("leetcode", "", "LeetCode handle")
	atcoder := fs.String("atcoder", "", "AtCoder handle")
	codechef := fs.String("codechef", "", "CodeChef handle")
	_ = fs.Parse(args[1:])

	switch sub {
	case "create":
		res, err := c.AdminService.CreateTrackedUser(ctx, *handle, domain.PlatformHandles{
			LeetCodeHandle: strPtr(*leetcode),
			AtCoderHandle:  strPtr(*atcoder),
			CodeChefHandle: strPtr(*codechef),
		})
		exitIfErr(err)
		fmt.Printf("[OK] User '%s' created (%d submissions, streak %d).\n", res.Handle, res.NewSubmissions, res.Streak)
	case "delete":
		exitIfErr(c.AdminService.DeleteUser(ctx, *handle))
		fmt.Printf("[OK] User '%s' deleted.\n", *handle)
	case "rename":
		exitIfErr(c.AdminService.RenameUser(ctx, *handle, *newHandle))
		fmt.Printf("[OK] User '%s' renamed to '%s'.\n", *handle, *newHandle)
	case "toggle":
		_, next, err := c.AdminService.SetEnabled(ctx, *handle, nil)
		exitIfErr(err)
		fmt.Printf("[OK] User '%s' enabled=%v.\n", *handle, next)
	default:
		printUsage()
		os.Exit(1)
	}
}

func runTracker(ctx context.Context, c *app.Container, args []string) {
	if len(args) > 0 && args[0] == "run" {
		res, err := c.TrackerService.TrackAllUsers(ctx)
		exitIfErr(err)
		fmt.Printf("[OK] Tracked %d users.\n", len(res))
		return
	}
	if len(args) > 0 && args[0] == "full" {
		fs := flag.NewFlagSet("tracker full", flag.ExitOnError)
		handle := fs.String("handle", "", "Optional single Codeforces handle")
		_ = fs.Parse(args[1:])
		if strings.TrimSpace(*handle) != "" {
			r, _ := c.TrackerService.TrackUserInitial(ctx, strings.TrimSpace(*handle), nil)
			if r.Error != nil {
				fmt.Printf("[ERR] %s: %s\n", r.Handle, *r.Error)
				os.Exit(1)
			}
			fmt.Printf("[OK] %s: %d submissions upserted\n", r.Handle, r.NewSubmissions)
			return
		}
		res, err := c.TrackerService.TrackAllUsersFull(ctx)
		exitIfErr(err)
		for _, r := range res {
			if r.Error != nil {
				fmt.Printf("[ERR] %s: %s\n", r.Handle, *r.Error)
			} else {
				fmt.Printf("[OK] %s: %d submissions upserted\n", r.Handle, r.NewSubmissions)
			}
		}
		return
	}
	printUsage()
	os.Exit(1)
}

func runContests(ctx context.Context, c *app.Container, args []string) {
	if len(args) > 0 && args[0] == "update" {
		n, err := c.ContestService.UpdateContests(ctx)
		exitIfErr(err)
		fmt.Printf("[OK] Synced %d contests.\n", n)
		return
	}
	printUsage()
	os.Exit(1)
}

func strPtr(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	v := strings.TrimSpace(s)
	return &v
}

func exitIfErr(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`TrackingCF CLI

Usage:
  trackingcf-cli setup --users=h1,h2
  trackingcf-cli user create --handle=<h> [--leetcode=l] [--atcoder=a] [--codechef=c]
  trackingcf-cli user delete --handle=<h>
  trackingcf-cli user rename --handle=<old> --new-handle=<new>
  trackingcf-cli user toggle --handle=<h>
  trackingcf-cli tracker run
  trackingcf-cli tracker full [--handle=<h>]
  trackingcf-cli contests update
  trackingcf-cli avatars normalize`)
}
