---
name: web-design-guidelines
description: Review UI code for Web Interface Guidelines compliance. Use when asked to "review my UI", "check accessibility", "audit design", "review UX", or "check my site against best practices".
metadata:
  author: vercel
  version: "1.0.0"
  argument-hint: <file-or-pattern>
---

# Web Interface Guidelines

Review files for compliance with Web Interface Guidelines.

## How It Works

1. Read the guidelines from the local `guidelines.md` file (pinned copy of Web Interface Guidelines)
2. Read the specified files (or prompt user for files/pattern)
3. Check against all rules in the local guidelines
4. Output findings in the terse `file:line` format

## Guidelines Source

The guidelines are stored locally in `guidelines.md` (pinned copy from [web-interface-guidelines](https://github.com/vercel-labs/web-interface-guidelines)). No network fetch required.

## Usage

When a user provides a file or pattern argument:
1. Read the local `guidelines.md` file alongside this SKILL.md
2. Read the specified files
3. Apply all rules from the guidelines
4. Output findings using the format specified in the guidelines

If no files specified, ask the user which files to review.
