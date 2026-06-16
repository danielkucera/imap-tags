#!/bin/bash -e
podman build -t ghcr.io/danielkucera/imap-tags .
podman push ghcr.io/danielkucera/imap-tags
