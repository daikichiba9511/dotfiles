#!/bin/bash
set -eu

# Store only appearance preferences, never Rex's full plist or runtime state.
domain="com.superlogical.rex"
/usr/bin/defaults write "$domain" Workspace.terminalFontName -string "UDEV Gothic 35NF"
/usr/bin/defaults write "$domain" Workspace.terminalFontPointSize -float 13
/usr/bin/defaults write "$domain" Workspace.terminalCursorBlinkIntervalMilliseconds -int 0
/usr/bin/defaults write "$domain" Workspace.terminalCursorBlinkUsesCustomInterval -bool false
