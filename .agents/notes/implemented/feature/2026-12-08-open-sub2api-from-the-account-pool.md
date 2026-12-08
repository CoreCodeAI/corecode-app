# Agent Note: Open Sub2API from the account pool tab

Status: implemented

## Problem

The account pool tab depends on corecode-engine, but the relay uses Sub2API for account management. Sub2API's admin console is reachable only through the operator's SSH tunnel.

## Decision

Keep `/site-insights?tab=pool` behind the Root guard. The tab opens `http://localhost:8080/admin/accounts` in a new tab and tells the operator to start `./tunnel.sh`. Sub2API owns sign-in and account changes. The console does not poll the engine from this tab or make background requests to localhost.

## Alternatives considered

A public reverse proxy would expose a credential-bearing management surface. Embedding the admin console would also couple two applications with separate login sessions. A link keeps both the network and authentication boundaries intact.

## Rollout

Publish the CoreCode console bundle. No server release, Sub2API change, or new credential is required. Overview and capacity keep reading their existing data sources; the handoff does not reinterpret engine metrics as Sub2API metrics.

## Verification

With a local console session, open the account pool tab and follow its link through the SSH tunnel. The destination is Sub2API's account management page; the CoreCode tab stays open.
