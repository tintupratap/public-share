package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AlecAivazis/survey/v2"
	"github.com/fatih/color"
	"github.com/manifoldco/promptui"
	"github.com/spf13/cobra"
	"github.com/vbauerster/mpb/v8"
	"github.com/vbauerster/mpb/v8/decor"
)

func main() {
	var parallel int
	var resume bool
	var retries int
	var outputJSON bool
	var episodesRange string
	var addedOnly bool

	var rootCmd = &cobra.Command{
		Use:   "nkiri-dl",
		Short: "CLI tool to search and download movies/series from Nkiri",
	}

	var downloadCmd = &cobra.Command{
		Use:   "download [query_or_url]",
		Short: "Search and download a movie or series",
		Args:  cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			var targetURL string
			var queryOrURL string

			if len(args) > 0 {
				queryOrURL = args[0]
			}

			if strings.HasPrefix(queryOrURL, "http://") || strings.HasPrefix(queryOrURL, "https://") {
				targetURL = queryOrURL
			} else {
				searchQuery := queryOrURL
				if searchQuery == "" {
					prompt := promptui.Prompt{
						Label: "Enter movie or series name to search",
						Validate: func(input string) error {
							if len(input) < 2 {
								return fmt.Errorf("search query too short")
							}
							return nil
						},
					}
					var err error
					searchQuery, err = prompt.Run()
					if err != nil {
						fmt.Printf("Prompt failed %v\n", err)
						return
					}
				}

				if !outputJSON {
					fmt.Printf("Searching for \"%s\"...\n", searchQuery)
				}
				results, err := Search(searchQuery)
				if err != nil {
					fmt.Printf("Search error: %v\n", err)
					return
				}

				if len(results) == 0 {
					if !outputJSON {
						fmt.Println("No results found.")
					}
					return
				}

				if outputJSON || episodesRange != "" || addedOnly {
					targetURL = results[0].URL
				} else {
					templates := &promptui.SelectTemplates{
						Label:    "{{ . }}",
						Active:   "\u27a4 {{ .Title | cyan }}",
						Inactive: "  {{ .Title }}",
						Selected: "\u27a4 {{ .Title | green }}",
					}

					prompt := promptui.Select{
						Label:     "Select an item",
						Items:     results,
						Templates: templates,
					}

					idx, _, err := prompt.Run()
					if err != nil {
						return
					}
					targetURL = results[idx].URL
				}
			}

			if !outputJSON {
				fmt.Println("Fetching details...")
			}
			details, err := GetMovieDetails(targetURL)
			if err != nil {
				fmt.Printf("Failed to fetch details: %v\n", err)
				return
			}

			if outputJSON {
				resolvedLinks := make([]map[string]interface{}, 0)
				for _, l := range details.DownloadLinks {
					direct, _ := ResolveDirectLink(l.URL)
					resolvedLinks = append(resolvedLinks, map[string]interface{}{
						"label":       l.Label,
						"originalUrl": l.URL,
						"directUrl":   direct,
						"season":      l.Season,
						"episode":     l.Episode,
					})
				}

				out := map[string]interface{}{
					"title":         details.CleanTitle,
					"year":          details.Year,
					"synopsis":      details.Synopsis,
					"trailerUrl":    details.Trailer,
					"status":        details.Status,
					"totalEpisodes": details.TotalEpisodes,
					"thumbnail":     details.Thumbnail,
					"downloadLinks": resolvedLinks,
				}
				json.NewEncoder(os.Stdout).Encode(out)
				return
			}

			if episodesRange == "" && !addedOnly {
				fmt.Printf("\nTitle: %s\n", color.CyanString(details.CleanTitle))
				fmt.Printf("Year: %s\n", details.Year)
				fmt.Printf("Status: %s\n", details.Status)
				fmt.Printf("Episodes: %s\n", details.TotalEpisodes)
				fmt.Printf("Size: %s\n", details.Size)
				fmt.Printf("Synopsis: %s...\n\n", strings.TrimSpace(details.Synopsis))
			}

			var selectedLinks []DownloadLink
			isSeries := false
			for _, l := range details.DownloadLinks {
				if l.Episode != "" {
					isSeries = true
					break
				}
			}

			if isSeries && (episodesRange != "" || addedOnly) {
				if addedOnly {
					addedBlockMatch := regexp.MustCompile(`(?i)Episode\s+([\d\s\-\&,]+)\s+Added`).FindStringSubmatch(details.Title)
					if len(addedBlockMatch) > 1 {
						numbersMatches := regexp.MustCompile(`\d+`).FindAllString(addedBlockMatch[1], -1)
						for _, l := range details.DownloadLinks {
							for _, n := range numbersMatches {
								if l.Episode == n || l.Episode == "0"+n {
									selectedLinks = append(selectedLinks, l)
									break
								}
							}
						}
					}
					if len(selectedLinks) == 0 && len(details.DownloadLinks) > 0 {
						selectedLinks = []DownloadLink{details.DownloadLinks[len(details.DownloadLinks)-1]}
					}
				} else if strings.Contains(episodesRange, "-") {
					parts := strings.Split(episodesRange, "-")
					start, _ := strconv.Atoi(parts[0])
					end, _ := strconv.Atoi(parts[1])
					for _, l := range details.DownloadLinks {
						ep, _ := strconv.Atoi(l.Episode)
						if ep >= start && ep <= end {
							selectedLinks = append(selectedLinks, l)
						}
					}
				} else if strings.Contains(episodesRange, ",") {
					eps := strings.Split(episodesRange, ",")
					for _, l := range details.DownloadLinks {
						for _, e := range eps {
							if l.Episode == strings.TrimSpace(e) || l.Episode == "0"+strings.TrimSpace(e) {
								selectedLinks = append(selectedLinks, l)
								break
							}
						}
					}
				} else {
					for _, l := range details.DownloadLinks {
						if l.Episode == strings.TrimSpace(episodesRange) || l.Episode == "0"+strings.TrimSpace(episodesRange) {
							selectedLinks = append(selectedLinks, l)
						}
					}
				}
			} else if len(details.DownloadLinks) == 1 || (isSeries && (episodesRange != "" || addedOnly)) {
				selectedLinks = details.DownloadLinks
			} else {
				var options []string
				options = append(options, "Download All")
				for _, l := range details.DownloadLinks {
					options = append(options, l.Label)
				}

				var selected []string
				prompt := &survey.MultiSelect{
					Message: "Select items to download:",
					Options: options,
				}
				err := survey.AskOne(prompt, &selected)
				if err != nil {
					return
				}

				if len(selected) == 0 {
					return
				}

				downloadAll := false
				for _, s := range selected {
					if s == "Download All" {
						downloadAll = true
						break
					}
				}

				if downloadAll {
					selectedLinks = details.DownloadLinks
				} else {
					for _, s := range selected {
						for _, l := range details.DownloadLinks {
							if l.Label == s {
								selectedLinks = append(selectedLinks, l)
								break
							}
						}
					}
				}
			}

			if len(selectedLinks) == 0 {
				return
			}

			baseDirName := regexp.MustCompile(`[/\\?%*:|"<>]+`).ReplaceAllString(details.CleanTitle, "")
			baseDirName = regexp.MustCompile(`\s+`).ReplaceAllString(baseDirName, ".")
			baseDir, _ := os.Getwd()
			baseDir = filepath.Join(baseDir, baseDirName)
			os.MkdirAll(baseDir, 0755)

			var wg sync.WaitGroup
			p := mpb.New(mpb.WithWaitGroup(&wg))
			sem := make(chan struct{}, parallel)

			for _, link := range selectedLinks {
				wg.Add(1)
				
				shortLabel := link.Label
				if len(shortLabel) > 20 {
					shortLabel = shortLabel[:17] + "..."
				}

				bar := p.AddBar(0,
					mpb.PrependDecorators(
						decor.Name(shortLabel+" - ", decor.WC{W: len(shortLabel) + 4}),
						decor.OnComplete(decor.Name("Downloading", decor.WCSyncSpaceR), "Done!"),
					),
					mpb.AppendDecorators(
						decor.CountersKibiByte("% .2f / % .2f"),
						decor.Percentage(decor.WCSyncSpace),
					),
				)

				go func(l DownloadLink, b *mpb.Bar) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()

					var lastErr error
					for r := 0; r <= retries; r++ {
						direct, err := ResolveDirectLink(l.URL)
						if err != nil {
							lastErr = err
							continue
						}

						cleanBase := regexp.MustCompile(`[^a-zA-Z0-9\s'()-]+`).ReplaceAllString(details.CleanTitle, "")
						cleanBase = regexp.MustCompile(`\s+`).ReplaceAllString(cleanBase, ".")

						fileName := ""
						targetDir := baseDir
						if l.Episode != "" {
							sNum := l.Season
							if sNum == "" {
								sNum = "01"
							}
							if len(sNum) == 1 {
								sNum = "0" + sNum
							}
							eNum := l.Episode
							if len(eNum) == 1 {
								eNum = "0" + eNum
							}

							if strings.Contains(cleanBase, ".S"+sNum) {
								fileName = fmt.Sprintf("%sE%s.mkv", cleanBase, eNum)
							} else {
								fileName = fmt.Sprintf("%s.S%sE%s.mkv", cleanBase, sNum, eNum)
							}
							targetDir = filepath.Join(baseDir, "S"+sNum)
							os.MkdirAll(targetDir, 0755)
						} else {
							year := details.Year
							if year != "" && !strings.Contains(cleanBase, year) {
								fileName = fmt.Sprintf("%s.(%s).mkv", cleanBase, year)
							} else {
								fileName = cleanBase + ".mkv"
							}
						}

						_, err = DownloadFile(direct, filepath.Join(targetDir, fileName), l.Label, DownloadOptions{
							Resume: resume,
							Bar:    b,
						})
						if err == nil {
							return
						}
						lastErr = err
						if r < retries {
							time.Sleep(time.Duration(r+1) * 2 * time.Second)
						}
					}
					b.Abort(false)
					fmt.Printf("\nFailed to download %s: %v\n", l.Label, lastErr)
				}(link, bar)
			}

			p.Wait()
			fmt.Println("\nAll tasks processed!")
		},
	}

	downloadCmd.Flags().IntVarP(&parallel, "parallel", "p", 10, "Number of parallel downloads (max 20)")
	downloadCmd.Flags().BoolVarP(&resume, "resume", "r", false, "Resume interrupted downloads")
	downloadCmd.Flags().IntVar(&retries, "retries", 3, "Number of retries for failed downloads")
	downloadCmd.Flags().BoolVar(&outputJSON, "json", false, "Output details in JSON format and exit")
	downloadCmd.Flags().StringVar(&episodesRange, "episodes", "", "Specific episode range (e.g. 1-16, 1,3,5 or 5)")
	downloadCmd.Flags().BoolVar(&addedOnly, "added", false, "Automatically download newly added episodes from the series page")

	rootCmd.AddCommand(downloadCmd)
	rootCmd.Execute()
}
