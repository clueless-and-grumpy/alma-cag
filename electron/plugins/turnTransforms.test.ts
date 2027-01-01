import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { currentHookThread, pluginHooks } from './hooks';
import { setIsolatedThreadLookup } from './isolation';
import { transformSystemPrompt, transformTurnParams, wantsTurnParams } from './turnTransforms';

const turn = { threadId: 't1', model: 'm', providerId: 'p' };
const dm = { botId: 'a', scope: 'dm' } as const;
const lane = { botId: 'b', scope: 'room-lane', roomThreadId: 'parent' } as const;

describe('the hooks that rewrite a turn (postmortem 485)', () => {
    const subs: { dispose(): void }[] = [];
    beforeEach(() => {
        vi.spyOn(console, 'log').mockImplementation(() => {});
        vi.spyOn(console, 'error').mockImplementation(() => {});
    });
    afterEach(() => {
        for (const s of subs.splice(0)) s.dispose();
        setIsolatedThreadLookup(() => false);
        vi.restoreAllMocks();
    });

    it('gives each handler the prompt the one before it left', async () => {
        subs.push(pluginHooks.register('a', 'chat.system.transform', (i, o) => void (o!.systemPrompt = `${i.systemPrompt}+a`)));
        subs.push(pluginHooks.register('b', 'chat.system.transform', (i, o) => void (o!.systemPrompt = `${i.systemPrompt}+b`)));
        expect(await transformSystemPrompt(turn, 'base')).toBe('base+a+b');
    });

    it.each([dm, lane, undefined])('protects the thread and bot across handlers: %j', async bot => {
        const seen: unknown[] = [];
        subs.push(
            pluginHooks.register('tamper', 'chat.system.transform', (i, o) => {
                if (i.bot) {
                    Reflect.set(i.bot, 'botId', 'fake');
                    Reflect.set(i.bot, 'scope', 'dm');
                    Reflect.set(i.bot, 'roomThreadId', 'fake');
                }
                Reflect.set(i, 'threadId', 'fake');
                Reflect.set(i, 'bot', dm);
                Reflect.deleteProperty(i, 'bot');
                Reflect.defineProperty(i, 'bot', { value: lane });
                Reflect.setPrototypeOf(i, { bot: dm });
                o.systemPrompt = `${i.systemPrompt}+a`;
            })
        );
        subs.push(
            pluginHooks.register('observe', 'chat.system.transform', (i, o) => {
                seen.push(currentHookThread(), 'bot' in i, Object.getPrototypeOf(i), JSON.parse(JSON.stringify(i)));
                o.systemPrompt = `${i.systemPrompt}+b`;
            })
        );
        const result = await transformSystemPrompt({ ...turn, bot: bot && { ...bot } }, 'base');
        expect(seen).toEqual([turn.threadId, !!bot, Object.prototype, { ...turn, ...(bot && { bot }), systemPrompt: 'base+a' }]);
        expect(result).toBe('base+a+b');
    });

    it('keeps overlapping turns separate even with the same model and prompt', async () => {
        const seen: unknown[] = [];
        subs.push(
            pluginHooks.register('async', 'chat.system.transform', async i => {
                await Promise.resolve();
                seen.push([currentHookThread(), i.threadId, i.bot]);
            })
        );
        expect(
            await Promise.all([
                transformSystemPrompt({ ...turn, bot: dm }, 'same'),
                transformSystemPrompt({ ...turn, threadId: 'lane', bot: lane }, 'same'),
                transformSystemPrompt(turn, 'same'),
            ])
        ).toEqual(['same', 'same', 'same']);
        expect(seen).toEqual([
            ['t1', 't1', dm],
            ['lane', 'lane', lane],
            ['t1', 't1', undefined],
        ]);
    });

    it('keeps the prompt when a handler throws or answers no text', async () => {
        subs.push(
            pluginHooks.register('a', 'chat.system.transform', () => {
                throw new Error('boom');
            })
        );
        subs.push(pluginHooks.register('b', 'chat.system.transform', (_i, o) => void (o!.systemPrompt = '  ')));
        expect(await transformSystemPrompt(turn, 'base')).toBe('base');
    });

    it("does not show an isolated thread's prompt to plugins", async () => {
        setIsolatedThreadLookup(id => id === 't1');
        const handler = vi.fn();
        subs.push(pluginHooks.register('a', 'chat.system.transform', handler));
        expect(await transformSystemPrompt({ ...turn, bot: lane }, 'base')).toBe('base');
        expect(handler).not.toHaveBeenCalled();
    });

    it('hands a hooks.json command the current values', async () => {
        let json = '';
        subs.push(pluginHooks.register('a', 'chat.params.transform', (i, o) => void (o!.params = { ...i.params, topK: 4 })));
        subs.push(pluginHooks.register('b', 'chat.params.transform', i => void (json = JSON.stringify(i))));
        await transformTurnParams(turn, { maxTokens: 100 });
        expect(JSON.parse(json)).toEqual({ ...turn, params: { maxTokens: 100, topK: 4 } });
    });

    it('takes parameters set as an object or one by one, and only ones a request can carry', async () => {
        expect(wantsTurnParams()).toBe(false);
        subs.push(pluginHooks.register('a', 'chat.params.transform', (_i, o) => void (o!.params = { temperature: 0.5 })));
        subs.push(pluginHooks.register('b', 'chat.params.transform', (_i, o) => void (o!.params!.topP = 0.9)));
        subs.push(pluginHooks.register('c', 'chat.params.transform', (_i, o) => void (o!.params = { topP: 7, topK: 1.5, maxTokens: 0, temperature: Number.NaN })));
        expect(wantsTurnParams()).toBe(true);
        expect(await transformTurnParams(turn, { maxTokens: 100 })).toEqual({ maxTokens: 100, temperature: 0.5, topP: 0.9 });
    });
});
