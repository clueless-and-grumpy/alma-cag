import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('./database-sqlite', () => ({ databaseService: { getSettings: () => null } }));
vi.mock('./mood-context', () => ({ loadMoodContext: () => ({ parentThreadPrompt: '', emotionPrompt: '', fatiguePrompt: '' }) }));
vi.mock('./persona-context', () => ({
    loadPersonaContext: () => ({
        userContext: '',
        ownerName: 'test',
        userMdMissing: false,
        soulContext: '',
        securityContext: '',
        fileMemoryContext: '',
        selfiePrompt: '',
        activeTasksPrompt: '',
        travelPrompt: '',
    }),
}));
vi.mock('./shellDetector', () => ({ getShellInfo: () => ({ type: 'powershell', path: 'test' }), isPwsh: () => false }));

import { buildBasePrompt, useGoTurnPrompt } from './turn-prompt';

const req = { threadId: 't1', now: new Date(0), crewCatalog: null, botId: 'not-authoritative' };
const text = { systemPrompt: 'Room lane · not-authoritative', dynamicContext: 'context', fileMemoryContext: 'memory' };
const dm = { botId: 'alpha', scope: 'dm' };
const lane = { botId: 'beta', scope: 'room-lane', roomThreadId: 'room' };

describe('the bot on the same Go base prompt', () => {
    afterEach(() => {
        useGoTurnPrompt('', '');
        vi.unstubAllGlobals();
        vi.restoreAllMocks();
    });

    it('uses only the framed result and projects the identity without editing prompt content', async () => {
        const frame = { result: { ...text, bot: { ...lane, name: 'ignored' } }, bot: dm };
        expect(await buildBasePrompt(req, frame)).toStrictEqual({ ...text, bot: lane });
        expect(await buildBasePrompt(req, { result: text })).toStrictEqual(text);
        expect(await buildBasePrompt(req, { ...frame, fallback: 'ambiguous' })).toStrictEqual(text);
        expect(await buildBasePrompt({ ...req, isolated: true }, frame)).toStrictEqual(text);
    });

    it('uses the same checks for HTTP results', async () => {
        const fetch = vi
            .fn()
            .mockResolvedValueOnce({ ok: true, json: () => ({ result: { ...text, bot: dm } }) })
            .mockResolvedValueOnce({ ok: true, json: () => ({ result: { ...text, bot: { ...dm, roomThreadId: 'room' } } }) });
        vi.stubGlobal('fetch', fetch);
        useGoTurnPrompt('https://bridge.invalid', 'test');
        expect(await buildBasePrompt(req)).toStrictEqual({ ...text, bot: dm });
        expect(await buildBasePrompt(req)).toStrictEqual(text);
        expect(fetch).toHaveBeenCalledTimes(2);
    });

    it('drops malformed identities without discarding the prompt', async () => {
        for (const bot of [
            null,
            false,
            'alpha',
            [],
            {},
            { botId: 'alpha' },
            { scope: 'dm' },
            { ...dm, botId: 1 },
            { ...dm, botId: ' ' },
            { ...dm, scope: 'room' },
            { ...dm, roomThreadId: null },
            { ...dm, scope: 'room-lane' },
            { ...lane, roomThreadId: 1 },
            { ...lane, roomThreadId: ' ' },
            { ...lane, roomThreadId: req.threadId },
        ]) {
            expect(await buildBasePrompt(req, { result: { ...text, bot } })).toStrictEqual(text);
        }
    });

    it('does not carry identity into a local fallback', async () => {
        vi.spyOn(console, 'warn').mockImplementation(() => {});
        const frame = { fallback: 'off', bot: dm };
        expect(await buildBasePrompt(req, frame)).not.toHaveProperty('bot');
        expect(await buildBasePrompt(req)).not.toHaveProperty('bot');
    });
});
