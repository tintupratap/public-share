package main

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/vbauerster/mpb/v8"
)

type DownloadOptions struct {
	Resume bool
	Bar    *mpb.Bar
}

var downloadClient = &http.Client{
	Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	},
}

func DownloadFile(downloadURL, dest, label string, options DownloadOptions) (string, error) {
	isDirectLink := regexp.MustCompile(`(?i)\.(mkv|mp4|avi|zip)$`).MatchString(downloadURL) || strings.Contains(downloadURL, "/d/")

	if !isDirectLink && (strings.Contains(downloadURL, "thenkiri.com") || strings.Contains(downloadURL, "downloadwella.com") || strings.Contains(downloadURL, ".html")) {
		txtPath := dest + ".txt"
		err := os.WriteFile(txtPath, []byte(downloadURL), 0644)
		return txtPath, err
	}

	var existingSize int64 = 0
	if options.Resume {
		if info, err := os.Stat(dest); err == nil {
			existingSize = info.Size()
		}
	}

	req, err := http.NewRequest("GET", downloadURL, nil)
	if err != nil {
		return "", err
	}

	if existingSize > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", existingSize))
	}

	resp, err := downloadClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && existingSize > 0 {
		headReq, _ := http.NewRequest("HEAD", downloadURL, nil)
		headResp, err := downloadClient.Do(headReq)
		if err == nil {
			defer headResp.Body.Close()
			totalRemoteSize, _ := strconv.ParseInt(headResp.Header.Get("Content-Length"), 10, 64)
			if existingSize >= totalRemoteSize && totalRemoteSize > 0 {
				if options.Bar != nil {
					options.Bar.SetTotal(totalRemoteSize, true)
					options.Bar.SetCurrent(totalRemoteSize)
				}
				return dest, nil
			}
		}
		existingSize = 0
		resp, err = downloadClient.Get(downloadURL)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	contentLen := resp.Header.Get("Content-Length")
	bodySize, _ := strconv.ParseInt(contentLen, 10, 64)
	totalSize := bodySize
	if resp.StatusCode == http.StatusPartialContent {
		totalSize += existingSize
	}

	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return "", err
	}
	defer out.Close()

	var bodyReader io.Reader = resp.Body
	if options.Bar != nil {
		options.Bar.SetTotal(totalSize, false)
		if existingSize > 0 {
			options.Bar.SetCurrent(existingSize)
		}
		bodyReader = options.Bar.ProxyReader(resp.Body)
	}

	_, err = io.Copy(out, bodyReader)
	
	if options.Bar != nil {
		if err == nil {
			options.Bar.SetCurrent(totalSize)
			options.Bar.SetTotal(totalSize, true) // Explicitly trigger completion
		} else {
			options.Bar.Abort(false)
		}
	}

	return dest, err
}
