package main

import (
	"crypto/tls"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-resty/resty/v2"
)

const BASE_URL = "https://thenkiri.com"

var client = resty.New().
	SetTLSClientConfig(&tls.Config{InsecureSkipVerify: true}).
	SetTimeout(15 * time.Second).
	SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")

func Search(query string) ([]MovieResult, error) {
	resp, err := client.R().
		SetQueryParam("s", query).
		SetQueryParam("post_type", "post").
		Get(BASE_URL + "/")

	if err != nil {
		return nil, err
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(resp.Body())))
	if err != nil {
		return nil, err
	}

	var results []MovieResult
	doc.Find("article, .entry-card, .post-content").Each(func(i int, s *goquery.Selection) {
		link := s.Find("a").First()
		href, _ := link.Attr("href")
		title := strings.TrimSpace(link.Text())
		if title == "" {
			title = strings.TrimSpace(s.Find("h2").Text())
		}
		img := s.Find("img").First()
		thumbnail, _ := img.Attr("src")

		if href != "" && strings.Contains(href, "thenkiri.com") &&
			!strings.Contains(href, "/category/") &&
			!strings.Contains(href, "/tag/") &&
			len(title) > 2 {

			exists := false
			for _, r := range results {
				if r.URL == href {
					exists = true
					break
				}
			}
			if !exists {
				results = append(results, MovieResult{
					Title:     title,
					URL:       href,
					Thumbnail: thumbnail,
				})
			}
		}
	})

	return results, nil
}

func GetMovieDetails(movieURL string) (*MovieDetails, error) {
	resp, err := client.R().Get(movieURL)
	if err != nil {
		return nil, err
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(resp.Body())))
	if err != nil {
		return nil, err
	}

	title := strings.TrimSpace(doc.Find("h1.entry-title").Text())
	if title == "" {
		title = strings.TrimSpace(doc.Find("title").Text())
		title = strings.Replace(title, " - TheNkiri", "", -1)
	}

	cleanTitle := regexp.MustCompile(`(?i)^DOWNLOAD\s+`).ReplaceAllString(title, "")
	cleanTitle = strings.TrimSpace(strings.Split(strings.Split(cleanTitle, "|")[0], " - ")[0])
	cleanTitle = regexp.MustCompile(`(?i)\((Episode|Season|Complete)[^)]*\)`).ReplaceAllString(cleanTitle, "")
	cleanTitle = regexp.MustCompile(`\s+`).ReplaceAllString(cleanTitle, " ")
	cleanTitle = strings.TrimSpace(cleanTitle)

	year := ""
	yearMatch := regexp.MustCompile(`\((\d{4})\)`).FindStringSubmatch(title)
	if len(yearMatch) > 1 {
		year = yearMatch[1]
	} else {
		urlYearMatch := regexp.MustCompile(`-(\d{4})-`).FindStringSubmatch(movieURL)
		if len(urlYearMatch) > 1 {
			year = urlYearMatch[1]
		}
	}

	status := ""
	mainText := strings.ToLower(doc.Find("#main").Text())
	if strings.Contains(mainText, "status : ongoing") || strings.Contains(mainText, "status: ongoing") {
		status = "Ongoing"
	} else if strings.Contains(mainText, "status : completed") || strings.Contains(mainText, "status: completed") || strings.Contains(mainText, "complete)") {
		status = "Completed"
	} else if strings.Contains(mainText, "aired") {
		status = "Aired"
	}

	synopsis := ""
	doc.Find("h2").Each(func(i int, s *goquery.Selection) {
		if strings.Contains(strings.ToLower(s.Text()), "synopsis") {
			synopsis = strings.TrimSpace(s.Next().Text())
		}
	})
	if synopsis == "" {
		doc.Find(".entry-content p").Each(func(i int, s *goquery.Selection) {
			if len(s.Text()) > 50 && synopsis == "" {
				synopsis = strings.TrimSpace(s.Text())
			}
		})
	}

	size := ""
	sizeDesc := doc.Find(".elementor-alert-description").FilterFunction(func(i int, s *goquery.Selection) bool {
		text := strings.ToLower(s.Text())
		return strings.Contains(text, "video is") || strings.Contains(text, "videos are")
	})
	if sizeDesc.Length() > 0 {
		size = strings.TrimSpace(sizeDesc.First().Text())
	} else {
		possibleSize := doc.Find(":contains('Download Size')").Text()
		if strings.Contains(possibleSize, "MB") || strings.Contains(possibleSize, "GB") {
			size = strings.Replace(possibleSize, "Download Size", "", -1)
			size = strings.TrimSpace(strings.Split(size, "\n")[0])
			size = regexp.MustCompile(`\s+`).ReplaceAllString(size, " ")
		}
	}

	trailer := ""
	doc.Find("iframe").Each(func(i int, s *goquery.Selection) {
		src, _ := s.Attr("src")
		if strings.Contains(src, "youtube.com") || strings.Contains(src, "youtube-nocookie.com") {
			trailer = src
		}
	})
	if trailer == "" {
		ytMatch := regexp.MustCompile(`youtube(?:-nocookie)?\.com(?:/|\\/)(?:embed(?:/|\\/)|watch\?v=)([a-zA-Z0-9_-]{11})`).FindStringSubmatch(string(resp.Body()))
		if len(ytMatch) > 1 {
			trailer = "https://www.youtube.com/embed/" + ytMatch[1]
		}
	}

	thumbnail, _ := doc.Find(".entry-content img").First().Attr("src")

	downloadLinks := []DownloadLink{}
	doc.Find("a[href*='download'], a[href*='wella'], a.wp-block-button__link").Each(func(i int, s *goquery.Selection) {
		linkURL, _ := s.Attr("href")
		label := strings.TrimSpace(s.Text())

		if linkURL == "" {
			return
		}

		isIrrelevant := strings.Contains(linkURL, "thenkiri.com/how-to-download") ||
			strings.Contains(linkURL, "thenkiri.com/cant-download") ||
			strings.Contains(linkURL, "thenkiri.com/category") ||
			strings.Contains(linkURL, "thenkiri.com/tag") ||
			linkURL == movieURL ||
			strings.Contains(label, "Cancel reply") ||
			strings.Contains(label, "Bollywood") ||
			strings.Contains(label, "Korean") ||
			strings.Contains(label, "Philippine") ||
			strings.Contains(label, "|")

		if strings.HasPrefix(linkURL, "http") && !isIrrelevant {
			if strings.Contains(linkURL, "thenkiri.com") {
				return
			}

			season := ""
			episode := ""
			enrichedLabel := label

			// Preceding headings logic for Season/Episode extraction
			s.PrevAllFiltered("h1, h2, h3, h4, h5, h6").First().Each(func(i int, h *goquery.Selection) {
				hText := strings.TrimSpace(h.Text())
				sMatch := regexp.MustCompile(`(?i)Season\s*(\d+)`).FindStringSubmatch(hText)
				eMatch := regexp.MustCompile(`(?i)Episode\s*(\d+)`).FindStringSubmatch(hText)

				if len(eMatch) > 1 {
					episode = eMatch[1]
					enrichedLabel = hText + " - " + label
					// Try to find season in earlier headings
					h.PrevAllFiltered("h1, h2, h3, h4, h5, h6").Each(func(i int, h2 *goquery.Selection) {
						if season == "" {
							sMatchInner := regexp.MustCompile(`(?i)Season\s*(\d+)`).FindStringSubmatch(h2.Text())
							if len(sMatchInner) > 1 {
								season = sMatchInner[1]
								if !strings.Contains(enrichedLabel, h2.Text()) {
									enrichedLabel = strings.TrimSpace(h2.Text()) + " " + enrichedLabel
								}
							}
						}
					})
				} else if len(sMatch) > 1 {
					season = sMatch[1]
					enrichedLabel = hText + " - " + label
				}
			})

			lowerLabel := strings.ToLower(label)
			isRealDownload := strings.Contains(linkURL, "wella") ||
				(strings.Contains(lowerLabel, "download") && (strings.Contains(lowerLabel, "movie") || strings.Contains(lowerLabel, "episode") || strings.Contains(lowerLabel, "series")))

			if isRealDownload {
				// Try to extract from URL if headings failed
				filenamePart := linkURL
				if lastSlash := strings.LastIndex(linkURL, "/"); lastSlash != -1 {
					filenamePart = linkURL[lastSlash:]
				}

				if episode == "" {
					epMatch := regexp.MustCompile(`(?i)S\d+E(\d+)`).FindStringSubmatch(filenamePart)
					if len(epMatch) > 1 {
						episode = epMatch[1]
					} else {
						epMatch = regexp.MustCompile(`(?i)[._]E(\d+)[._]`).FindStringSubmatch(filenamePart)
						if len(epMatch) > 1 {
							episode = epMatch[1]
						}
					}
				}
				if season == "" {
					sMatch := regexp.MustCompile(`(?i)S(\d+)`).FindStringSubmatch(filenamePart)
					if len(sMatch) > 1 {
						season = sMatch[1]
					}
				}

				// Generate a better label if we have season/episode
				finalLabel := enrichedLabel
				if episode != "" {
					sNum := season
					if sNum == "" {
						sNum = "01"
					}
					if len(sNum) == 1 {
						sNum = "0" + sNum
					}
					eNum := episode
					if len(eNum) == 1 {
						eNum = "0" + eNum
					}
					
					finalLabel = fmt.Sprintf("S%sE%s", sNum, eNum)
				}

				alreadyAdded := false
				for _, dl := range downloadLinks {
					if dl.URL == linkURL {
						alreadyAdded = true
						break
					}
				}
				if !alreadyAdded {
					downloadLinks = append(downloadLinks, DownloadLink{
						Label:   finalLabel,
						URL:     linkURL,
						Season:  season,
						Episode: episode,
					})
				}
			}
		}
	})

	totalEpisodesCount := 0
	for _, l := range downloadLinks {
		if l.Episode != "" {
			totalEpisodesCount++
		}
	}

	finalStatus := status
	if finalStatus == "" {
		if totalEpisodesCount > 0 {
			finalStatus = "Ongoing"
		} else {
			finalStatus = "Aired"
		}
	}

	totalEpisodesStr := "1"
	if totalEpisodesCount > 0 {
		totalEpisodesStr = fmt.Sprintf("%d", totalEpisodesCount)
	}

	return &MovieDetails{
		Title:         title,
		CleanTitle:    cleanTitle,
		Synopsis:      synopsis,
		Size:          size,
		Trailer:       trailer,
		DownloadLinks: downloadLinks,
		Thumbnail:     thumbnail,
		Year:          year,
		Status:        finalStatus,
		TotalEpisodes: totalEpisodesStr,
	}, nil
}

func ResolveDirectLink(hostURL string) (string, error) {
	if strings.Contains(hostURL, "thenkiri.com") && !strings.Contains(hostURL, "download") {
		return hostURL, nil
	}

	idMatch := regexp.MustCompile(`(?i)https?://[^/]+/([a-z0-9]+)`).FindStringSubmatch(hostURL)
	if len(idMatch) < 2 {
		return hostURL, nil
	}
	id := idMatch[1]

	formData := url.Values{}
	formData.Set("op", "download2")
	formData.Set("id", id)
	formData.Set("rand", "")
	formData.Set("referer", "https://thenkiri.com/")
	formData.Set("method_free", "")
	formData.Set("method_premium", "")

	resp, err := client.R().
		SetHeader("Content-Type", "application/x-www-form-urlencoded").
		SetHeader("Referer", hostURL).
		SetBody(formData.Encode()).
		Post(hostURL)

	if err != nil {
		return hostURL, err
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(resp.Body())))
	if err != nil {
		return hostURL, err
	}

	directLink := ""
	doc.Find("a[href*='/d/']").Each(func(i int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		lowerHref := strings.ToLower(href)
		if strings.Contains(lowerHref, ".mkv") || strings.Contains(lowerHref, ".mp4") || strings.Contains(lowerHref, ".avi") || strings.Contains(lowerHref, ".zip") {
			directLink = href
		}
	})

	if directLink != "" {
		return directLink, nil
	}

	// Fallback
	doc.Find("a").Each(func(i int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if regexp.MustCompile(`(?i)\.(mkv|mp4|avi|zip)$`).MatchString(href) {
			directLink = href
		}
	})

	if directLink != "" {
		return directLink, nil
	}

	return hostURL, nil
}
