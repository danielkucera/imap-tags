#!/bin/bash -e
podman build -t danielkucera/imap-tags .
podman push danielkucera/imap-tags
