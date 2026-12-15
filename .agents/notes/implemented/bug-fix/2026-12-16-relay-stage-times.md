# Agent Note: Measure HTTP transport stages on relay requests

Status: implemented

## Problem

Pre-channel and outbound build timings stop before the HTTP exchange. A long delay before model output can include connection acquisition, upload, upstream processing and earlier calls.

## Decision

Use httptrace on the relay HTTP client and attach a snapshot to admin_info. Capture offsets in microseconds from Client.Do, connection reuse when known, elapsed call time, call count and cumulative elapsed time for earlier calls. Callbacks share a lock and never retain the pooled request context.

## Alternatives considered

A single duration cannot distinguish waiting for a connection from waiting for a response. Recording a list of all attempts would grow the log with retry depth.

## Consequences

The first HTTP byte can precede model output. The transport may retry internally or receive a response before the write completes. Missing events have no offset. Previous call time excludes body consumption and gaps. Each observed HTTP request adds bounded log data and trace callbacks. WebSocket exchanges have separate paths.

## Verification

Two HTTP calls against a local server verify reuse, previous elapsed time and visibility in the administrator section. Channel and service tests passed with environment proxies cleared for the test process, including three race runs of the focused tests.
