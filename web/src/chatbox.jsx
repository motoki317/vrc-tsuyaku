import { createEffect, createMemo, createSignal, Show, flush, untrack } from 'solid-js';
import { errorMessage } from './i18n.js';
import { isSubmitKey, Saved, savedMark, settledSetting } from './setting.jsx';

const tokens = ['{{.Original}}', '{{.Translation}}', '{{.SourceLang}}', '{{.TargetLang}}'];
const presets = {
  coded: 'value.presetBoth',
  translation: 'value.presetTranslation',
  plain: 'value.presetOriginal',
  custom: 'value.presetCustom',
};

function chatboxField(app, key, saved, options) {
  return settledSetting(
    app,
    (s, raw) => {
      const value = key === 'Address' ? raw.trim() : raw;
      if (s.Chatbox[key] === value) return false;
      s.Chatbox[key] = value;
    },
    saved,
    options,
  );
}

function textField(app, key, saved, refused) {
  const field = chatboxField(app, key, saved, {
    keepOnError: true,
    describe: e => (e && refused(e)) || errorMessage(app.t, e, 'error.notSaved'),
  });
  const [focused, setFocused] = createSignal(false);
  // Keep the selection intact if settings.yaml changes while the player is typing.
  const shown = createMemo(last => field.draft() ?? (focused() ? last : app.settings().Chatbox[key]));
  return { ...field, shown, setFocused };
}

function Address({ app, field, saved }) {
  return (
    <div class="field-group">
      <div class="label-row">
        <label class="field-label" for="address">
          {app.t('label.address')}
        </label>
        <Saved app={app} id="address" field={saved} />
      </div>
      <div class="field-row">
        <input
          id="address"
          class="input mono"
          autocomplete="off"
          spellcheck="false"
          aria-describedby="address-error"
          value={field.shown()}
          onFocus={() => field.setFocused(true)}
          aria-invalid={field.error() ? 'true' : undefined}
          onInput={e => field.input(e.currentTarget.value)}
          onBlur={() => {
            field.setFocused(false);
            field.settle();
          }}
          onKeyDown={e => {
            if (isSubmitKey(e)) field.settle();
          }}
        />
      </div>
      <p id="address-error" class="error-text" hidden={!field.error()}>
        {field.message()}
      </p>
    </div>
  );
}

function createPreview(app, box, template) {
  const [example, setExample] = createSignal(),
    [error, setError] = createSignal();
  const body = createMemo(() => {
    // A merged phrase stays at the older bubble's position in the log.
    const phrase = app.log.rows.reduce(
      (latest, row) =>
        row.flow === 'self' && row.translation != null && row.phraseId > (latest?.phraseId ?? 0) ? row : latest,
      null,
    );
    return JSON.stringify({
      template: template(),
      readingBase: box().ReadingBase,
      readingFactor: box().ReadingFactor,
      original: phrase?.original ?? app.t('value.sampleOriginal'),
      translation: phrase?.translation ?? app.t('value.sampleTranslation'),
      sourceLang: phrase?.source ?? 'ja',
      targetLang: phrase?.target ?? 'en',
    });
  });
  let wanted, answered, pending;
  function load() {
    wanted = body();
    if (pending) return pending;
    if (answered === wanted) return Promise.resolve(!error());
    pending = (async () => {
      try {
        for (;;) {
          const sent = wanted;
          try {
            const reply = await app.api('chatbox/preview', { method: 'POST', body: sent });
            const result = await reply.json();
            const { readingBase: base, readingFactor: factor } = JSON.parse(sent);
            setExample({ ...result, base, factor });
            if (sent !== wanted) continue;
            setError(null);
            answered = sent;
            return true;
          } catch (e) {
            if (sent !== wanted) continue;
            if (e.status) setError({ template: JSON.parse(sent).template, message: e.message });
            answered = e.status && e.status < 500 ? sent : null;
            return !e.status;
          }
        }
      } finally {
        pending = null;
      }
    })();
    return pending;
  }
  createEffect(
    () => !app.phase() && app.screen() === 'settings' && app.sub() === 'chatbox' && body(),
    active => {
      if (active) untrack(load);
    },
  );
  return { example, detail: () => (error()?.template === template() ? error().message : null), load };
}

export function ChatboxCheck({ app, heading }) {
  const [pending, setPending] = createSignal(false),
    [error, setError] = createSignal();
  async function change(e) {
    const input = e.currentTarget,
      action = input.checked ? 'on' : 'off';
    setPending(true);
    setError(null);
    flush();
    try {
      await app.update('chatbox/' + action, { method: 'POST' });
    } catch (err) {
      setError(err);
    } finally {
      input.checked = app.state.chatbox;
      setPending(false);
    }
  }
  return (
    <>
      <label class="chatbox-check">
        <input
          type="checkbox"
          aria-labelledby={heading}
          aria-disabled={pending() ? 'true' : undefined}
          checked={app.state.chatbox}
          onClick={e => {
            if (pending()) e.preventDefault();
          }}
          onChange={change}
        />
        {!heading && app.t('label.chatbox')}
      </label>
      <span class="error-text" role="alert" hidden={!error()}>
        {errorMessage(app.t, error())}
      </span>
    </>
  );
}

export function Chatbox({ app }) {
  const box = () => app.settings().Chatbox;
  const saved = savedMark(app),
    readingSaved = savedMark(app),
    addressSaved = savedMark(app);
  const templateInvalid = message => app.t('error.templateInvalid') + ' ' + message;
  const address = textField(app, 'Address', addressSaved, e => e.status === 400 && app.t('error.address')),
    template = textField(app, 'Template', saved, e => e.code === 'template' && templateInvalid(e.message));
  const preview = createPreview(app, box, template.shown);
  const [custom, setCustom] = createSignal();
  const selected = () => {
    const value = template.shown();
    if (custom() === value) return 'custom';
    return Object.keys(app.state.templates).find(key => app.state.templates[key] === value) ?? 'custom';
  };
  const detail = () => preview.detail() ?? (template.error()?.code === 'template' ? template.error().message : null);
  const invalid = () => detail() != null || !!template.error();
  let area, selection;
  async function saveTemplate() {
    const value = template.draft();
    if (value === undefined) return;
    const accepted = value === app.state.settings.Chatbox.Template || (await preview.load());
    if (value !== template.draft()) return;
    if (accepted) await template.settle();
    else if (preview.detail() != null) app.announce(templateInvalid(preview.detail()));
  }
  function insert(text, replace) {
    const focused = document.activeElement === area;
    setCustom(template.shown());
    flush();
    area.focus();
    if (replace) area.select();
    else if (!focused && selection) area.setSelectionRange(...selection);
    // Native insertion keeps the player's undo history.
    if (!document.execCommand?.('insertText', false, text)) {
      area.setRangeText(text, area.selectionStart, area.selectionEnd, 'end');
      area.dispatchEvent(new Event('input', { bubbles: true }));
    }
  }
  function preset(key, button) {
    if (key === 'custom') {
      setCustom(template.shown());
      return;
    }
    insert(app.state.templates[key], true);
    flush();
    setCustom(undefined);
    button.focus();
  }
  createEffect(template.shown, value => {
    setCustom(previous => (previous === value ? previous : undefined));
  });
  createEffect(
    () => [app.screen(), app.sub()],
    (_, previous) => {
      if (previous)
        untrack(() => {
          address.settle();
          saveTemplate();
        });
    },
  );
  const number = (n, min, max = min) =>
    new Intl.NumberFormat(app.language(), { minimumFractionDigits: min, maximumFractionDigits: max }).format(n);
  const seconds = n => app.t('value.seconds', { n: number(n, 0, 2) });
  function reading(key, property, label) {
    const id = 'reading-' + key,
      field = chatboxField(app, property, readingSaved);
    const text = () =>
      key === 'base' ? seconds(box()[property]) : app.t('value.factor', { n: number(box()[property], 1) });
    return (
      <div class="reading-control">
        <div class="level-heading">
          <label for={id}>{app.t(label)}</label>
          <span class="value" id={id + '-value'}>
            {text()}
          </span>
        </div>
        <input
          type="range"
          id={id}
          step={key === 'base' ? '0.5' : '0.1'}
          min={app.state.reading[key].min}
          max={app.state.reading[key].max}
          value={box()[property]}
          disabled={!!app.state.settingsError}
          aria-valuetext={text()}
          aria-describedby={id + '-error'}
          aria-invalid={field.error() ? 'true' : undefined}
          {...field.events(input => input.valueAsNumber)}
        />
        <p class="error-text" id={id + '-error'} hidden={!field.error()}>
          {field.message()}
        </p>
      </div>
    );
  }
  const example = preview.example;
  const formula = () => {
    if (!example()?.text) return '';
    const { base, factor, reading, seconds: times } = example();
    const text = app.t('value.readingFormula', {
      base: seconds(base),
      count: app.t(reading.characters === 1 ? 'value.character' : 'value.characters', {
        n: number(reading.characters, 0),
      }),
      rate: seconds(reading.secondsPerCharacter),
      factor: number(factor, 0, 2),
    });
    return app.t('value.readingTotal', { total: seconds(times), formula: text });
  };
  return (
    <>
      <div class="chatbox-heading">
        <h2 id="chatbox-heading" class="sub-title">
          {app.t('label.chatbox')}
        </h2>
        <ChatboxCheck app={app} heading="chatbox-heading" />
      </div>
      <Address app={app} field={address} saved={addressSaved} />
      <div class="field-group">
        <div class="label-row">
          <span class="field-label" id="message-label">
            {app.t('label.message')}
          </span>
          <Saved app={app} id="template" field={saved} />
        </div>
        <div id="presets" class="segmented" role="group" aria-labelledby="message-label">
          {Object.entries(presets).map(([key, label]) => (
            <button
              type="button"
              class="segment"
              aria-pressed={String(selected() === key)}
              onClick={e => preset(key, e.currentTarget)}
            >
              {app.t(label)}
            </button>
          ))}
        </div>
        <div id="custom" hidden={selected() !== 'custom'}>
          <div id="tokens" class="chips" role="group" aria-label={app.t('label.insert')}>
            {tokens.map(token => (
              <button
                type="button"
                class="chip mono"
                aria-label={app.t('action.insertToken', { token })}
                onMouseDown={e => e.preventDefault()}
                onClick={() => insert(token, false)}
              >
                {token}
              </button>
            ))}
          </div>
          <textarea
            id="template"
            class="input mono template"
            rows="3"
            spellcheck="false"
            aria-labelledby="message-label"
            aria-describedby="template-error"
            value={template.shown()}
            aria-invalid={invalid() ? 'true' : undefined}
            ref={el => (area = el)}
            onFocus={() => template.setFocused(true)}
            onInput={e => {
              template.input(e.currentTarget.value);
              setCustom(e.currentTarget.value);
            }}
            onBlur={() => {
              template.setFocused(false);
              selection = [area.selectionStart, area.selectionEnd];
              saveTemplate();
            }}
          />
        </div>
        <div id="template-error" class="error-text" hidden={!invalid()}>
          {detail() != null ? (
            <>
              <span>{app.t('error.templateInvalid')}</span>
              <code class="mono">{detail()}</code>
            </>
          ) : (
            template.message()
          )}
        </div>
      </div>
      <section class="field-group" aria-labelledby="reading-label">
        <div class="label-row">
          <h3 class="field-label" id="reading-label">
            {app.t('label.readingTime')}
          </h3>
          <Saved app={app} id="reading" field={readingSaved} />
        </div>
        {reading('base', 'ReadingBase', 'label.readingBase')}
        {reading('factor', 'ReadingFactor', 'label.readingFactor')}
      </section>
      <section class="field-group" aria-labelledby="preview-label">
        <h3 class="field-label" id="preview-label">
          {app.t('label.preview')}
        </h3>
        <div id="preview" class="preview">
          <Show when={example()?.text}>
            <div class="page">
              <p>{example()?.text}</p>
              <span class="page-timer" aria-hidden="true" style={{ 'animation-duration': example().seconds + 's' }} />
            </div>
          </Show>
        </div>
        <p id="reading-example" class="hint" hidden={!example()?.text}>
          {formula()}
        </p>
      </section>
    </>
  );
}
