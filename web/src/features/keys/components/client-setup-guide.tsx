/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
/**
 * CoreCode fork: one place that tells a customer how to point their tools at
 * this gateway, with their own key filled in. The clients offered follow the
 * key's group (`useSetupClients`): Claude Code alone for a Claude Code only
 * group, and Codex or OpenAI-compatible tools where the group serves them.
 *
 * The key bar and the snippet show a masked key; their copy buttons fetch the
 * real key and copy it alone or inside the snippet. That is why this does not
 * use `CodeBlockCopyButton` or `CopyButton`: both copy the text they display.
 */
import { useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  ArrowRightLeft,
  Check,
  Copy,
  KeyRound,
  Loader2,
  Plus,
  TriangleAlert,
} from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { displayKeyName } from '@/features/canvas-studio/lib/canvas-link'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { useStatus } from '@/hooks/use-status'
import { handleServerError } from '@/lib/handle-server-error'
import { cn } from '@/lib/utils'

import { fetchTokenKey } from '../api'
import {
  buildCCSwitchURL,
  buildClientSetupSnippet,
  buildMagpieImportURL,
  buildVerifyCommand,
  CLIENT_TARGETS,
  getAnthropicBaseUrl,
  getSetupTitle,
  maskApiKey,
  pickClaudeModels,
  pickCodexModel,
  type ClientSetupTarget,
  type SetupClient,
} from '../lib/client-setup'
import { openDeepLink } from '../lib/open-deep-link'
import { createStarterKey } from '../lib/quick-create-key'
import {
  getTargetHint,
  TARGET_LABELS,
  TARGET_SOURCES,
} from '../lib/setup-labels'
import { useNow } from '../lib/use-now'
import { useSetupClients } from '../lib/use-setup-clients'
import type { ApiKey } from '../types'

const CLIENT_LABELS: Record<SetupClient, string> = {
  'claude-code': 'Claude Code',
  codex: 'Codex',
  openai: 'Other tools',
}

interface ClientSetupGuideProps {
  /** Keys the customer can pick from; the first enabled one is preselected. */
  keys: ApiKey[]
  keysLoading?: boolean
  className?: string
  /** Renders a heading above the guide from the selected key's setup title. */
  renderHeading?: (title: string) => ReactNode
}

export function ClientSetupGuide(props: ClientSetupGuideProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { status } = useStatus()
  const { copyToClipboard } = useCopyToClipboard({ notify: false })
  const [client, setClient] = useState<SetupClient>('claude-code')
  const [target, setTarget] = useState<ClientSetupTarget>('magpie')
  const [pickedKeyId, setPickedKeyId] = useState<number | null>(null)
  const [busy, setBusy] = useState<
    'copy' | 'key' | 'cc-switch' | 'magpie' | 'create' | null
  >(null)
  // The key made here, until the keys list the parent passes includes it.
  const [createdKey, setCreatedKey] = useState<ApiKey | null>(null)
  // The deep link that was just opened; its app may not be installed.
  const [deepLinkOpened, setDeepLinkOpened] = useState<
    'cc-switch' | 'magpie' | null
  >(null)
  const [copied, setCopied] = useState<'copy' | 'key' | 'verify' | null>(null)

  const now = useNow()
  // The server marks a key expired on its first use after the expiry, so an
  // unused expired key still has status 1.
  const listedKeys = props.keys.filter(
    (key) =>
      key.status === 1 &&
      !(key.expired_time > 0 && key.expired_time * 1000 <= now)
  )
  const usableKeys =
    createdKey && !listedKeys.some((key) => key.id === createdKey.id)
      ? [...listedKeys, createdKey]
      : listedKeys
  const selectedKey =
    usableKeys.find((key) => key.id === pickedKeyId) ?? usableKeys[0] ?? null
  const { clients, models } = useSetupClients(selectedKey)
  // Switching to a key that offers other clients falls back to its first one.
  const activeClient = clients.includes(client) ? client : clients[0]
  const targets = CLIENT_TARGETS[activeClient]
  const activeTarget = targets.includes(target) ? target : targets[0]
  const providerName = status?.system_name?.trim() || 'CoreCode'
  const baseUrl = getAnthropicBaseUrl(
    typeof status?.server_address === 'string'
      ? status.server_address
      : undefined,
    window.location.origin
  )
  const placeholderKey = t('sk-your-key')
  const showCreate = !selectedKey && !props.keysLoading
  const snippet = buildClientSetupSnippet(activeTarget, {
    baseUrl,
    apiKey: selectedKey ? maskApiKey(selectedKey.key) : placeholderKey,
    providerName,
    models,
  })
  const verifyCommand = buildVerifyCommand(
    activeClient,
    baseUrl,
    t('Reply with ok')
  )

  const resolveKey = async (): Promise<string | null> => {
    if (!selectedKey) return null
    try {
      const result = await queryClient.fetchQuery({
        queryKey: ['client-setup', 'secret', selectedKey.id],
        queryFn: () => fetchTokenKey(selectedKey.id),
        staleTime: Infinity,
        gcTime: 5 * 60 * 1000,
      })
      if (result.success && result.data?.key) return `sk-${result.data.key}`
      handleServerError(result, t('Failed to copy to clipboard'))
    } catch (error) {
      handleServerError(error, t('Failed to copy to clipboard'))
    }
    return null
  }

  const handleCreateKey = async () => {
    setBusy('create')
    try {
      const created = await createStarterKey(
        queryClient,
        status?.default_use_auto_group === true
      )
      setCreatedKey(created)
      setPickedKeyId(created.id)
      toast.success(t('API key created. It is filled into the config below.'))
      void queryClient.invalidateQueries({
        queryKey: ['dashboard', 'overview'],
      })
      void queryClient.invalidateQueries({ queryKey: ['keys'] })
    } catch (error) {
      handleServerError(error, t('Failed to create API key'))
    } finally {
      setBusy(null)
    }
  }

  const flashCopied = (which: 'copy' | 'key' | 'verify') => {
    setCopied(which)
    window.setTimeout(() => setCopied(null), 1800)
  }

  /** Copies `build(full key)`; `which` names the button that shows progress. */
  const copyWithKey = async (
    which: 'copy' | 'key',
    build: (apiKey: string) => string
  ) => {
    setBusy(which)
    try {
      const pendingKey = resolveKey()
      const text = pendingKey.then((apiKey) => {
        // No key to copy: the rejection makes the clipboard drop the write.
        if (!apiKey) throw new Error('no API key')
        return build(apiKey)
      })
      // Hand over the promise before awaiting anything: Safari accepts a
      // clipboard write only during the click.
      const copied = await copyToClipboard(text)
      if (!(await pendingKey)) return
      if (!copied) {
        toast.error(t('Failed to copy to clipboard'))
        return
      }
      flashCopied(which)
      if (which === 'copy') toast.success(t('Copied with your full API key'))
    } finally {
      setBusy(null)
    }
  }

  const handleCopySnippet = () =>
    copyWithKey('copy', (apiKey) =>
      buildClientSetupSnippet(activeTarget, {
        baseUrl,
        apiKey,
        providerName,
        models,
      })
    )

  const handleCopyKey = () => copyWithKey('key', (apiKey) => apiKey)

  const handleCopyVerify = async () => {
    if (await copyToClipboard(verifyCommand)) flashCopied('verify')
  }

  const handleOpenCCSwitch = async (app: 'claude' | 'codex') => {
    setBusy('cc-switch')
    try {
      const apiKey = await resolveKey()
      if (!apiKey) return
      openDeepLink(
        buildCCSwitchURL({
          app,
          name: providerName,
          serverAddress: baseUrl,
          apiKey,
          models: {
            model:
              app === 'codex'
                ? pickCodexModel(models)
                : pickClaudeModels(models)[0],
          },
        })
      )
      setDeepLinkOpened('cc-switch')
    } finally {
      setBusy(null)
    }
  }

  const handleOpenMagpie = async () => {
    setBusy('magpie')
    try {
      const apiKey = await resolveKey()
      if (!apiKey) return
      openDeepLink(
        buildMagpieImportURL({
          baseUrl,
          apiKey,
          providerName,
          logo: status?.logo,
        })
      )
      setDeepLinkOpened('magpie')
    } finally {
      setBusy(null)
    }
  }

  return (
    <div className={cn('flex min-w-0 flex-col gap-3', props.className)}>
      {props.renderHeading?.(t(getSetupTitle(clients)))}
      {selectedKey && (
        <div className='flex min-w-0 items-center gap-3 rounded-xl border px-3 py-2.5'>
          <span
            className='bg-primary/10 text-primary flex size-9 shrink-0 items-center justify-center rounded-lg'
            aria-hidden
          >
            <KeyRound className='size-4' />
          </span>
          <div className='flex min-w-0 flex-1 flex-col items-start gap-0.5'>
            {usableKeys.length > 1 ? (
              <Select
                value={String(selectedKey.id)}
                onValueChange={(value) => setPickedKeyId(Number(value))}
              >
                <SelectTrigger
                  size='sm'
                  aria-label={t('API key')}
                  className='max-w-full'
                >
                  <SelectValue>
                    <span className='truncate font-medium'>
                      {displayKeyName(selectedKey.name, t)}
                    </span>
                  </SelectValue>
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    {usableKeys.map((key) => (
                      <SelectItem key={key.id} value={String(key.id)}>
                        {displayKeyName(key.name, t)}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            ) : (
              <span className='max-w-full truncate text-sm font-medium'>
                {displayKeyName(selectedKey.name, t)}
              </span>
            )}
            <span className='text-muted-foreground max-w-full truncate text-xs'>
              <span className='font-mono'>{maskApiKey(selectedKey.key)}</span>
              {' · '}
              {t('Copying fills in the full key')}
            </span>
          </div>
          <Button
            variant='outline'
            size='sm'
            className='shrink-0'
            onClick={handleCopyKey}
            disabled={busy === 'key'}
          >
            <CopyIcon busy={busy === 'key'} copied={copied === 'key'} />
            {t(copied === 'key' ? 'Copied' : 'Copy Key')}
          </Button>
        </div>
      )}
      {clients.length > 1 && (
        <Tabs
          value={activeClient}
          onValueChange={(value) => setClient(value as SetupClient)}
          className='max-w-full min-w-0'
        >
          <TabsList
            variant='line'
            aria-label={t('Client')}
            className='no-scrollbar max-w-full justify-start overflow-x-auto'
          >
            {clients.map((item) => (
              <TabsTrigger key={item} value={item} className='flex-none px-2.5'>
                {t(CLIENT_LABELS[item])}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
      )}
      <Tabs
        value={activeTarget}
        onValueChange={(value) => setTarget(value as ClientSetupTarget)}
        className='max-w-full min-w-0'
      >
        <TabsList
          aria-label={t('Setup method')}
          className='no-scrollbar max-w-full justify-start overflow-x-auto'
        >
          {targets.map((item) => (
            <TabsTrigger key={item} value={item} className='flex-none px-2.5'>
              {TARGET_LABELS[item]}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>

      <p className='text-muted-foreground text-xs leading-relaxed text-pretty'>
        {getTargetHint(activeTarget, t)}
        {activeTarget.endsWith('magpie') && (
          <>
            {' '}
            <a
              href='https://usemagpie.ai/'
              target='_blank'
              rel='noreferrer'
              className='text-primary hover:underline'
            >
              usemagpie.ai
            </a>
          </>
        )}
      </p>

      <div className='bg-muted/40 min-w-0 overflow-hidden rounded-xl border'>
        <div className='flex items-center justify-between gap-2 border-b py-1.5 pr-1.5 pl-4'>
          <span className='text-muted-foreground truncate font-mono text-xs'>
            {TARGET_SOURCES[activeTarget]}
          </span>
          {showCreate ? (
            <Button
              size='sm'
              onClick={handleCreateKey}
              disabled={busy === 'create'}
            >
              {busy === 'create' ? (
                <Loader2 className='animate-spin' data-icon='inline-start' />
              ) : (
                <Plus data-icon='inline-start' />
              )}
              {t('Create API Key')}
            </Button>
          ) : (
            <Button
              size='sm'
              onClick={handleCopySnippet}
              disabled={busy === 'copy' || props.keysLoading}
            >
              <CopyIcon busy={busy === 'copy'} copied={copied === 'copy'} />
              {t(copied === 'copy' ? 'Copied' : 'Copy config')}
            </Button>
          )}
        </div>
        <pre
          className='overflow-x-auto px-4 py-3.5 font-mono text-[12.5px] leading-relaxed'
          aria-label={t('Configuration snippet')}
        >
          <code>{snippet}</code>
        </pre>
      </div>

      {(activeTarget === 'cc-switch' || activeTarget === 'codex-cc-switch') &&
        selectedKey && (
          <Button
            className='self-start'
            size='sm'
            onClick={() =>
              handleOpenCCSwitch(
                activeTarget === 'codex-cc-switch' ? 'codex' : 'claude'
              )
            }
            disabled={busy === 'cc-switch'}
          >
            {busy === 'cc-switch' ? (
              <Loader2 className='animate-spin' data-icon='inline-start' />
            ) : (
              <ArrowRightLeft data-icon='inline-start' />
            )}
            {t('Import to CC Switch')}
          </Button>
        )}
      {deepLinkOpened === 'cc-switch' &&
        (activeTarget === 'cc-switch' ||
          activeTarget === 'codex-cc-switch') && (
          <p className='text-muted-foreground text-xs'>
            {t(
              'Nothing happened? Install CC Switch first, or copy the config instead.'
            )}
          </p>
        )}

      {(activeTarget === 'magpie' || activeTarget === 'codex-magpie') &&
        selectedKey && (
          <Button
            className='self-start'
            size='sm'
            onClick={handleOpenMagpie}
            disabled={busy === 'magpie'}
          >
            {busy === 'magpie' ? (
              <Loader2 className='animate-spin' data-icon='inline-start' />
            ) : (
              <ArrowRightLeft data-icon='inline-start' />
            )}
            {t('Add to Magpie')}
          </Button>
        )}
      {deepLinkOpened === 'magpie' &&
        (activeTarget === 'magpie' || activeTarget === 'codex-magpie') && (
          <p className='text-muted-foreground text-xs'>
            {t(
              'Nothing happened? Install Magpie first, or copy the config instead.'
            )}
          </p>
        )}

      {showCreate && (
        <div className='bg-primary/5 border-primary/20 flex flex-wrap items-center justify-between gap-3 rounded-xl border px-3.5 py-3'>
          <p className='text-sm'>
            {t(
              'Create an API key and it fills in here automatically. Name, group and limits can be changed later.'
            )}
          </p>
          <Button variant='outline' size='sm' render={<Link to='/keys' />}>
            <KeyRound data-icon='inline-start' />
            {t('Create with custom settings')}
          </Button>
        </div>
      )}

      <div className='flex flex-col gap-2.5 border-t pt-3'>
        <div className='flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5'>
          <span className='text-muted-foreground shrink-0 text-xs'>
            {t('Check the connection')}
          </span>
          <Button
            variant='outline'
            size='sm'
            onClick={handleCopyVerify}
            className='bg-muted/40 max-w-full min-w-0 font-mono text-xs'
            aria-label={`${t('Copy')}: ${verifyCommand}`}
          >
            <span className='truncate'>{verifyCommand}</span>
            {copied === 'verify' ? (
              <Check className='text-success' data-icon='inline-end' />
            ) : (
              <Copy className='text-muted-foreground' data-icon='inline-end' />
            )}
          </Button>
        </div>
        {activeClient === 'claude-code' && (
          <p className='text-muted-foreground flex items-start gap-1.5 text-xs leading-relaxed text-pretty'>
            <TriangleAlert
              className='text-warning mt-0.5 size-3.5 shrink-0'
              aria-hidden
            />
            {t(
              'Unset ANTHROPIC_API_KEY and run /logout first if you signed in to claude.ai.'
            )}
          </p>
        )}
      </div>
    </div>
  )
}

/** A copy button's icon: a spinner while copying, a check once copied. */
function CopyIcon(props: { busy: boolean; copied: boolean }) {
  if (props.busy) {
    return <Loader2 className='animate-spin' data-icon='inline-start' />
  }
  if (props.copied) return <Check data-icon='inline-start' />
  return <Copy data-icon='inline-start' />
}
