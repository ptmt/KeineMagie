// Bound the complete operation, including body decoding, and settle on abort
// even when a transport does not cooperate. Late fulfillment has no consumer.
export function boundedOperation(operation, {signal, timeout = 8000} = {}) {
  return new Promise((resolve, reject) => {
    let timer, settled = false;
    const finish = (fn, value) => {
      if (settled) return;
      settled = true; clearTimeout(timer); signal?.removeEventListener('abort', cancel); fn(value);
    };
    const cancel = () => finish(reject, new DOMException('Read replaced', 'AbortError'));
    if (signal?.aborted) { cancel(); return; }
    signal?.addEventListener('abort', cancel, {once:true});
    timer = setTimeout(() => finish(reject, new DOMException('Read timed out', 'TimeoutError')), timeout);
    try { Promise.resolve(operation()).then(value => finish(resolve, value), error => finish(reject, error)); }
    catch (error) { finish(reject, error); }
  });
}

// Only called by an explicit copy action. Preserve the exact result, never HTML.
export async function copyText(text) {
  if (typeof text !== 'string' || !text.length) throw new Error('Empty clipboard text');
  if (globalThis.isSecureContext && globalThis.navigator?.clipboard?.writeText) {
    try { await navigator.clipboard.writeText(text); return; } catch { /* use legacy copy */ }
  }
  const active = document.activeElement;
  const inputSelection = active && typeof active.selectionStart === 'number' ? [active.selectionStart, active.selectionEnd, active.selectionDirection] : null;
  const selection = document.getSelection();
  const ranges = selection ? Array.from({length:selection.rangeCount}, (_, i) => selection.getRangeAt(i).cloneRange()) : [];
  const scroll = [window.scrollX, window.scrollY];
  const textarea = document.createElement('textarea');
  textarea.value = text; textarea.readOnly = true;
  textarea.setAttribute('aria-hidden', 'true');
  textarea.style.cssText = 'position:fixed;top:0;left:0;width:1px;height:1px;opacity:0;pointer-events:none;font-size:16px';
  document.body.append(textarea);
  try {
    textarea.focus({preventScroll:true}); textarea.select(); textarea.setSelectionRange(0, text.length);
    if (!document.execCommand('copy')) throw new Error('Clipboard denied');
  } finally {
    textarea.remove();
    active?.focus({preventScroll:true});
    if (selection) { selection.removeAllRanges(); for (const range of ranges) selection.addRange(range); }
    if (inputSelection) active.setSelectionRange(...inputSelection);
    window.scrollTo(...scroll);
  }
}

// Optional section code must not hold up the shell's identity request. Apply
// only the latest identity when an import finishes, including a current 401.
export function createLazySection({load, visible, loading = () => {}, failed = () => {}}) {
  let view = null, flight = null, identity = [null], initialized = false;
  function ensure() {
    if (flight) return flight;
    loading(true);
    const task = Promise.resolve().then(() => view ? null : load()).then(mount => {
      // Retain a partially initialized mount so explicit retry cannot duplicate
      // its DOM/global listeners; only completed initialization may route alone.
      if (!view) view = mount();
      view.identity(...identity);
      view.route();
      initialized = true;
    }).catch(() => { failed(); }).finally(() => {
      if (flight === task) { flight = null; loading(false); }
    });
    flight = task;
    return task;
  }
  return {
    identity(...args) { identity = args; view?.identity(...args); },
    route() { if (initialized) view.route(); else if (visible()) void ensure(); },
    localize() { view?.localize(); }
  };
}

export function readiness(session) {
  if (!session?.user?.id) return 'signed-out';
  if (typeof session.csrf_token !== 'string' || !session.csrf_token) return 'session-unavailable';
  if (!session.provider) return 'provider-loading';
  if (session.provider.connected !== true) return 'provider-required';
  return typeof session.provider.selected_model === 'string' && session.provider.selected_model.trim() ? 'ready' : 'model-unavailable';
}

export function validDirection(source, target) {
  return (source === 'de' && ['ru', 'de'].includes(target)) || (source === 'ru' && target === 'de');
}

export function inputPayload(text, source = 'ru', instructions = '', target = source === 'de' ? 'ru' : 'de') {
  text = text.trim();
  if (!text || [...text].length > 8000) throw new Error('Enter text between 1 and 8000 characters.');
  if (!validDirection(source, target)) throw new Error('Unsupported language direction.');
  if (typeof instructions !== 'string' || [...instructions].length > 1000) throw new Error('Instructions must be at most 1000 characters.');
  return { text, source_language: source, target_language: target, ...(instructions ? { instructions } : {}) };
}

export const translationPresets = Object.freeze([
  { id: 'friendly', name: 'Freundlich', instructions: 'Use a friendly, warm and natural tone while preserving the original meaning.' },
  { id: 'formal', name: 'Formell', instructions: 'Use a formal, professional tone and appropriate polite forms of address while preserving the original meaning.' }
]);

export function promptStore(storage, ownerID) {
  if (typeof ownerID !== 'string' || !ownerID) throw new Error('A verified account ID is required.');
  const key = `keinemagie:translation-prompts:v1:${encodeURIComponent(ownerID)}`;
  const valid = item => item && typeof item.id === 'string' && /^custom-[a-zA-Z0-9-]+$/.test(item.id) && typeof item.name === 'string' && item.name.trim() && [...item.name].length <= 60 && typeof item.instructions === 'string' && item.instructions.trim() && [...item.instructions].length <= 1000;
  const clean = ({id, name, instructions}) => ({id, name, instructions});
  const list = () => {
    try {
      const value = JSON.parse(storage.getItem(key));
      return Array.isArray(value) ? value.filter(valid).map(clean).filter((item, index, all) => all.findIndex(other => other.id === item.id) === index).slice(0, 50) : [];
    } catch { return []; }
  };
  return {
    list,
    save(item) {
      // Project explicitly onto nonsecret text fields; never serialize session state.
      item = clean(item);
      item.name = item.name.trim();
      if (!valid(item)) throw new Error('Invalid shortcut.');
      const items = list().filter(existing => existing.id !== item.id);
      if (items.length >= 50) throw new Error('At most 50 shortcuts.');
      storage.setItem(key, JSON.stringify([...items, item]));
      return item;
    },
    remove(id) { storage.setItem(key, JSON.stringify(list().filter(item => item.id !== id))); }
  };
}

export function swapDraft(source, text, translation, target = source === 'de' ? 'ru' : 'de') {
  return { source: target, target: source, text: translation || text };
}

export async function startProviderConnection(api, csrf) {
  const value = await api.request('/v1/provider/connect', { method: 'POST', body: {}, csrf });
  if (typeof value?.bootstrap_token !== 'string' || !value.bootstrap_token || !Number.isFinite(value.expires_in) || value.expires_in <= 0 || value.expires_in > 300) throw new Error('Invalid provider connection response');
  return value;
}

export async function startBrowserPairing(api, csrf) {
 const value = await api.request('/v1/web/pairing/start', { method: 'POST', body: {}, csrf });
 if (!/^[A-HJ-NP-Z2-9]{4}-[A-HJ-NP-Z2-9]{4}$/.test(value?.user_code) || value.expires_in !== 300 || value.interval !== 3) throw new Error('Invalid pairing response');
 return value;
}

export async function startAppleLogin(api, csrf, signal) {
  const value = await api.request('/v1/auth/apple/start', { method: 'POST', body: {}, csrf, ...(signal ? {signal} : {}) });
  const url = new URL(value?.authorization_url);
  if (url.origin !== 'https://appleid.apple.com' || url.pathname !== '/auth/authorize' || url.username || url.password || url.hash) throw new Error('Invalid Apple authorization response');
  return url.href;
}

export function createAPI(fetcher = globalThis.fetch.bind(globalThis)) {
  return {
    async request(path, { method = 'GET', body, form, csrf, signal, onResponse, owner, activityOwner, passageOwner } = {}) {
      const canonicalUnit = /^\/v1\/learning\/episodes\/[A-Za-z0-9_-]{1,200}\/transcript-units\/cs1_[a-f0-9]{64}\.u(?:0|[1-9]\d{0,3})$/.test(path);
      const spokenQuery = /^\/v1\/learning\/coach\/spoken\?id=[A-Za-z0-9_-]{1,128}$/.test(path);
      const vocabularyQuery = /^\/v1\/learning\/vocabulary\?language=(?:de|ru)&job_id=[A-Za-z0-9_-]{1,200}$/.test(path);
      const activityQuery = /^\/v1\/learning\/activity\?start=\d{4}-\d{2}-\d{2}&time_zone=[A-Za-z0-9_+-]+(?:(?:%2F)[A-Za-z0-9_+-]+)*(?:&days=(?:[1-9]|[12]\d|3[01]))?$/.test(path);
      const podcastPage = /^\/v1\/podcasts\?cursor=\d{1,20}\.[A-Za-z0-9_-]{1,128}$/.test(path);
      if ((!/^\/v1\/[A-Za-z0-9/_-]+$/.test(path) && !podcastPage && !vocabularyQuery && !activityQuery && !spokenQuery && !canonicalUnit) || path.split('/').some(part => part === '.' || part === '..')) throw new Error('Only same-origin API paths are allowed');
      const headers = { Accept: 'application/json' };
      if (path === '/v1/podcasts' && method === 'POST') headers['X-Transcript-Capability'] = 'canonical-v1';
      // Library rows never need transcripts; an opened episode reads its own detail.
      if (method === 'GET' && (podcastPage || path === '/v1/podcasts' || path === '/v1/podcasts/subscriptions')) headers['X-Podcast-View'] = 'summary';
      if (owner) headers['X-Translation-Owner'] = owner;
      if (activityOwner) headers['X-Activity-Owner'] = activityOwner;
      if (passageOwner) headers['X-Passage-Owner'] = passageOwner;
      if (body !== undefined && form !== undefined) throw new Error('Choose one request body');
      if (body !== undefined) headers['Content-Type'] = 'application/json';
      if (csrf) headers['X-CSRF-Token'] = csrf;
      const response = await fetcher(path, { method, headers, credentials: 'same-origin', cache: 'no-store', redirect: 'error', signal, ...(form !== undefined ? {body: form} : body === undefined ? {} : { body: JSON.stringify(body) }) });
      onResponse?.({status:response.status});
      if (response.status === 204) return null;
      const value = await response.json().catch(() => null);
      if (!response.ok) {
        const error = new Error('The request could not be completed.');
        error.status = response.status;
        error.code = typeof value?.code === 'string' ? value.code : '';
        if (method === 'POST' && /^\/v1\/learning\/dictations\/[A-Za-z0-9_-]+\/audio\/\d+$/.test(path) &&
            response.status === 409 && error.code === 'speech_recovery_needed' &&
            value.reason === 'completed_audio_unavailable' && typeof value.retry_token === 'string' && /^[a-f0-9]{64}$/.test(value.retry_token)) {
          error.reason = value.reason;
          error.retry_token = value.retry_token;
        }
        error.remaining = Number.isInteger(value?.remaining) ? value.remaining : undefined;
        error.retry_after = Number.isInteger(value?.retry_after) ? value.retry_after : undefined;
        const retryHeader = response.headers?.get('Retry-After');
        const retrySeconds = retryHeader && (/^\d+$/.test(retryHeader) ? Number(retryHeader) : Math.ceil((Date.parse(retryHeader)-Date.now())/1000));
        if (Number.isFinite(retrySeconds) && retrySeconds >= 0) error.retry_after = Math.max(error.retry_after || 0, retrySeconds);
        error.limits = value?.limits && typeof value.limits === 'object' ? value.limits : null;
        throw error;
      }
      if (value === null) { const error = new Error('The server returned an invalid response.'); error.code = 'invalid_response'; error.status = response.status; throw error; }
      return value;
    }
  };
}

// Dated episodes first, newest first; ties and unknown dates retain feed order.
export function latestPodcastEpisodes(feed) {
  const time = episode => { const value=Date.parse(episode.published); return Number.isFinite(value)?value:-Infinity; };
  return [...(feed.episodes || [])].sort((a,b)=>time(b)-time(a)||0).slice(0,3);
}

// Owner-scoped in-memory library. No credentials, URLs or transcripts are persisted.
export function createPodcasts({api, changed = () => {}, unauthorized = () => {}, visible = () => true, schedule = setTimeout, unschedule = clearTimeout, now = Date.now, random = Math.random, readTimeout = 8000} = {}) {
  const state = {phase:'guest', feeds:[], jobs:[], limits:null, worker:false, error:'', readError:false, readWaiting:false, refreshError:'', refreshing:false, pending:new Set(), route:{kind:'library'}};
  let session = null, epoch = 0, readVersion = 0, active = false, timer = null, rounds = 0, loading = null, refreshFlight = null;
  const controllers = new Set();
  const reads = new Map(), readControllers = new Set();
  let readUntil = 0, readFailures = 0, readThrottle = null, actionError = '', readMessage = '';
  const isReadThrottle = error => error.status === 429 && (!error.code || error.code === 'podcast_read_rate_limit');
  let pollVersion = 0, readRecoveryStopped = false;
  function stop() { pollVersion++; unschedule(timer); timer = null; state.readWaiting = false; }
  function emit() { changed(state); }
  function identity(value) {
    const ownerChanged=session?.user?.id !== value?.user?.id;
    if (ownerChanged || session?.csrf_token !== value?.csrf_token) {
      epoch++; inflight.clear(); detailCache.clear(); stop(); controllers.forEach(c => c.abort()); controllers.clear(); readControllers.clear(); loading = null; refreshFlight = null; state.refreshing = false;
      reads.clear(); readUntil = 0; readFailures = 0; readThrottle = null; readRecoveryStopped = false; state.readError = false;
      state.pending = new Set(); actionError = ''; readMessage = ''; state.error = ''; state.refreshError = ''; rounds = 0;
      if (ownerChanged) {
        state.feeds = []; state.jobs = []; state.worker = false; state.limits = null;
        state.phase = value?.user?.id ? 'idle' : 'guest';
      } else {
        // Keep mounted same-owner content across session renewal, never a grant.
        state.jobs=state.jobs.map(job=>job.translation_recovery?withoutGrant(job):job);
        for (const job of state.jobs) if (job.segments) detailCache.set(job.id,job);
        if (state.phase==='loading') state.phase='idle';
      }
    }
    session = value; emit();
  }
  function request(path, options = {}) {
    if (!session?.user?.id) return Promise.reject(new Error('Sign in required'));
    const reading = !options.method || options.method === 'GET';
    const version = readVersion, readKey = `${version}:${path}`;
    if (reading && reads.has(readKey)) return reads.get(readKey);
    if (reading && now() < readUntil) return Promise.reject(readThrottle);
    const run = epoch, controller = new AbortController(); controllers.add(controller);
    if (reading) readControllers.add(controller);
    const task = (async () => {
    try {
      const perform = () => api.request(path, {...options, csrf:session.csrf_token, signal:controller.signal, onResponse:response=>{
        if (run === epoch && response.status === 401) {
          identity(null); unauthorized(Object.assign(new Error('Authentication required'), {status:401}));
        }
        options.onResponse?.(response);
      }});
      const value = await (reading || options.bounded ? boundedOperation(perform,{signal:controller.signal,timeout:readTimeout}) : perform());
      if (run !== epoch || (reading && version !== readVersion)) throw new DOMException('Stale account or preparation', 'AbortError');
      return value;
    } catch (error) {
      if (run === epoch && error.status === 401) { identity(null); unauthorized(error); }
      if (run === epoch && version === readVersion && reading && (isReadThrottle(error) || (readThrottle && error.status >= 500))) {
        const serverDelay = Number.isFinite(error.retry_after) && error.retry_after >= 0 ? error.retry_after*1000 : 0;
        readUntil = Math.max(readUntil, now() + Math.max(serverDelay, Math.min(60000, 5000*2**Math.min(readFailures,4))) + Math.floor(random()*1000));
        readThrottle = error;
      }
      throw error;
    } finally { controller.abort(); controllers.delete(controller); readControllers.delete(controller); }
    })();
    if (reading) {
      reads.set(readKey, task);
      const clear = () => { if (reads.get(readKey) === task) reads.delete(readKey); };
      task.then(clear, clear);
    }
    return task;
  }
  // Later pages arrive before anything renders, so rows never jump into place.
  async function jobPages() {
    const first = await request('/v1/podcasts');
    if (!Array.isArray(first?.items)) return first;
    const items = [...first.items];
    let next = first.next_cursor;
    for (let page = 1; next && page < 20; page++) {
      const value = await request(`/v1/podcasts?cursor=${next}`);
      if (!Array.isArray(value?.items)) throw new Error('Invalid library');
      items.push(...value.items.filter(job => !items.some(known => known.id === job.id)));
      next = value.next_cursor;
    }
    return {...first, items};
  }
  async function load() {
    if (!session?.user?.id) return;
    if (loading) return loading;
    if (now() < readUntil) { poll(); emit(); return; }
    const run = epoch, version = readVersion, detailsAtStart=new Map(detailCache);
    readRecoveryStopped = false; state.readError = false; readMessage = '';
    state.phase = state.phase === 'loaded' ? 'loaded' : 'loading'; state.error = actionError; emit();
    const task = (async () => {
      try {
        const results = await Promise.allSettled([request('/v1/podcasts/subscriptions'), jobPages()]);
        const failed = results.find(r=>r.status==='rejected'&&r.reason.status===401) || results.find(r=>r.status==='rejected');
        if (failed) throw failed.reason;
        const [feeds,jobs] = results.map(r=>r.value);
        if (run !== epoch || version !== readVersion) return;
        if (!Array.isArray(feeds.items) || !Array.isArray(jobs.items)) throw new Error('Invalid library');
        state.feeds = feeds.items;
        let refreshDetail;
        state.jobs = jobs.items.map(job=>{
          const prior=state.jobs.find(j=>j.id===job.id);
          if (prior && detailCache.get(job.id)!==detailsAtStart.get(job.id)) return prior;
          if (!prior?.segments || job.segments) return job;
          // A list can omit the transcript, but never inherit an old grant.
          const merged={...prior,...job,segments:prior.segments,translation_recovery:job.translation_recovery,
            translation_pending:job.translation_pending,error:job.error,error_code:job.error_code};
          // Rows carry the summary state only; keep the text already loaded for it.
          if (job.summary && !job.summary.result && prior.summary?.state===job.summary.state) merged.summary=prior.summary;
          if (state.route.kind==='job' && state.route.id===job.id && (job.updated_at!==prior.updated_at || isActive(prior) && !isActive(job))) refreshDetail=job.id;
          detailCache.set(job.id,merged);
          return merged;
        });
        if (state.route.kind==='job' && !state.jobs.some(j=>j.id===state.route.id)) {
          const detailJob=detailCache.get(state.route.id);
          if (detailJob) state.jobs.push(detailJob.translation_recovery && detailsAtStart.get(detailJob.id)===detailJob ? withoutGrant(detailJob) : detailJob);
        }
        state.worker = jobs.worker_available === true; state.phase = 'loaded';
        state.limits = jobs.limits || null;
        if (refreshDetail) await detail(refreshDetail);
        if (run !== epoch || version !== readVersion) return;
        if (now() >= readUntil) { readUntil = 0; readFailures = 0; readThrottle = null; }
      } catch (error) { if (run === epoch && version === readVersion) {
        // Count failed library rounds once, regardless of sibling request order
        // or error class. An expired 429 must not survive as a zero-delay loop.
        readFailures++;
        if (isReadThrottle(error) || (readThrottle && (!error.status || error.status >= 500))) {
          const serverDelay = Number.isFinite(error.retry_after) && error.retry_after >= 0 ? error.retry_after*1000 : 0;
          readUntil = Math.max(readUntil, now() + Math.max(serverDelay, Math.min(60000, 5000*2**Math.min(readFailures-1,4))));
          readThrottle = error;
        } else { readUntil = 0; readThrottle = null; }
        readMessage = podcastError(error);
        state.error = actionError || readMessage; state.readError = !actionError && isReadThrottle(error);
        if (state.phase !== 'loaded') state.phase = 'error';
      } }
      finally { if (run === epoch && loading === task) { loading = null; if (version === readVersion) { poll(); emit(); } } }
    })();
    loading = task; return task;
  }
  function invalidateReads() {
    readVersion++; loading = null;
    readControllers.forEach(controller => controller.abort()); readControllers.clear();
  }
  async function reconcile() {
    // Admission may finish while a pre-admission snapshot is still in flight.
    // Fence that snapshot, then read again; joining it is not reconciliation.
    const run = epoch;
    readVersion++;
    if (loading) await loading;
    if (run === epoch) await load();
  }
  function refreshAll(id) {
    if (refreshFlight) return refreshFlight;
    if (!session?.user?.id || !session.csrf_token) return Promise.resolve();
    const run = epoch;
    state.refreshing = true; actionError = ''; state.error = ''; stop(); emit();
    const task = (async () => {
      let failure = '';
      try {
        // Drain an older snapshot before discovery; polling stays read-only.
        if (loading) await loading;
        if (run !== epoch) return;
        const path = id ? `/v1/podcasts/subscriptions/${apiID(id)}/refresh` : '/v1/podcasts/subscriptions/refresh';
        const result = await request(path, {method:'POST', body:{}});
        if (result.failed > 0) failure = 'Feeds konnten nicht aktualisiert werden. Gespeicherte Folgen bleiben verfügbar.';
      } catch (error) {
        if (error.name !== 'AbortError') failure = 'Feeds konnten nicht aktualisiert werden. Gespeicherte Folgen bleiben verfügbar.';
      }
      if (run !== epoch) return;
      // Reload even on partial discovery failure; keep cached rows if GET fails.
      if (loading) await loading;
      if (run !== epoch) return;
      await load();
      if (run === epoch) state.refreshError = failure;
    })().finally(() => {
      if (run === epoch) { refreshFlight = null; state.refreshing = false; poll(); emit(); }
    });
    refreshFlight = task; return task;
  }
  function poll() {
    stop();
    if (!active || !visible() || !session || state.refreshing || rounds >= 120 || [...state.pending].some(key=>key.includes(':cancel:'))) return;
    const version = pollVersion, run = epoch;
    const tick = async () => {
      if (version !== pollVersion || run !== epoch || !active || !visible()) return;
      timer = null; rounds++; await load();
    };
    // At most five automatic read recoveries. Long server windows are honored
    // without holding an unbounded timer; a later explicit read may try again.
    if (readThrottle) {
      const delay = Math.max(1000, readUntil-now());
      if (readRecoveryStopped || readFailures > 5 || delay > 600000) return;
      timer = schedule(tick, delay);
      state.readWaiting = timer != null && state.readError && !actionError;
    } else if (!readMessage && (state.jobs.some(j => isActive(j)) || state.feeds.some(f => f.refreshing === true))) {
      timer = schedule(tick, 5000);
    }
  }
  async function activate(hash, {job} = {}) {
    active = hash === '#podcasts' || hash.startsWith('#podcasts/'); stop();
    state.route = parsePodcastRoute(hash);
    if(job&&state.route.kind==='job'&&job.id===state.route.id&&session?.user?.id){detailCache.set(job.id,job);saveJob(job);}
    emit();
    if (active && visible()) {
      rounds = 0;
      if(state.route.kind==='job'&&session?.user?.id){
        const id=state.route.id;
        // Detail is usable independently of slow feed/library context.
        const context=load();
        if(!job)await detail(id);
        void context;
      } else await load();
    }
  }
  function pause() { active = false; stop(); emit(); }
  function preparation(feed, episode) { return state.jobs.find(j => j.feed_id === feed.id && j.episode_id === episode.id) || state.jobs.find(j => j.id === episode.preparation?.id) || episode.preparation || null; }
  function directJobs() {
    const linked = new Set(state.feeds.flatMap(f => (f.episodes || []).map(e => e.preparation?.id).filter(Boolean)));
    return state.jobs.filter(j => !j.feed_id && !j.episode_id && !linked.has(j.id));
  }
  const inflight = new Map();
  function mutation(key, path, options, project = value => value) {
    if (inflight.has(key)) return inflight.get(key);
    const run = epoch; state.pending.add(key); actionError = ''; state.error = ''; state.readError = false; emit();
    const task = request(path, options).then(value => {
      if (run !== epoch) throw new DOMException('Stale account', 'AbortError');
      return project(value);
    }).catch(error => { if (run === epoch && error.name !== 'AbortError') { actionError = podcastError(error); state.error = actionError; state.readError = false; state.readWaiting = false; } throw error; })
      .finally(() => { if (inflight.get(key) === task) inflight.delete(key); if (run === epoch) { state.pending.delete(key); poll(); emit(); } });
    inflight.set(key,task); return task;
  }
  function saveJob(job) { state.jobs = [job, ...state.jobs.filter(j => j.id !== job.id)]; return job; }
  function prepare(feed_id, episode_id, source_language = 'de') {
    return mutation(`${session?.user?.id}:prepare:${feed_id}:${episode_id}`, '/v1/podcasts', {method:'POST',body:{feed_id,episode_id,source_language}}, saveJob);
  }
  const detailCache=new Map();
  async function detail(id) {
    const version = readVersion, run=epoch;
    let value = await request(`/v1/podcasts/${apiID(id)}`);
    if (run!==epoch || version !== readVersion) throw new DOMException('Stale preparation', 'AbortError');
    if (value?.id!==id) throw new Error('Invalid episode');
    const prior=state.jobs.find(job=>job.id===id);
    if (prior?.segments && !Array.isArray(value.segments)) {
      value={...value,segments:prior.segments,summary:value.summary??prior.summary};
    }
    if (state.route.kind==='job' && state.route.id===id) state.error=actionError||readMessage;
    detailCache.set(id,value); saveJob(value); emit(); return value;
  }
  function withoutGrant(job) {
    return {...job,translation_recovery:undefined,translation_pending:true};
  }
  const recoveryKey=id=>`${session?.user?.id}:translation-recovery:${id}`;
  const recoveryPending=id=>state.pending.has(recoveryKey(id));
  async function recoverTranslation(snapshot,consent) {
    const id=snapshot.id, run=epoch, key=recoveryKey(id), route=state.route;
    const plan=translationRecovery(snapshot);
    const allowed=()=>run===epoch && session?.user?.id && session.csrf_token && state.worker && !recoveryPending(id) &&
      state.route===route && (['library','feed'].includes(route.kind) || (route.kind==='job' && route.id===id)) &&
      JSON.stringify(translationRecovery(state.jobs.find(j=>j.id===id)))===JSON.stringify(plan);
    if (!plan || !allowed()) return;
    if (consent(plan)!==true || !allowed()) return;
    const body=plan.blocked.length?{action:'retry_remaining',token:plan.token,confirm_duplicate_quota:true}
                    :{action:'continue',token:plan.token};
    const path=`/v1/podcasts/${apiID(id)}/translation-recovery`;
    invalidateReads(); stop(); state.pending.add(key); actionError=state.error=''; emit();
    try {
      let queued, failure;
      try {
        queued=await request(path,{method:'POST',body,bounded:true,passageOwner:session.user.id});
      } catch(error) {
        if (run!==epoch) return;
        failure=error;
      }
      if (run!==epoch) return;
      // Even a lost acknowledgement can mean admission. Retire the grant before
      // unlocking, including when the independent GET also fails.
      invalidateReads();
      const prior=state.jobs.find(j=>j.id===id);
      if (prior) {
        const accepted=queued?.id===id && isActive(queued);
        const retained=withoutGrant(accepted?{...prior,state:queued.state,error:undefined,error_code:undefined}:prior);
        detailCache.set(id,retained); saveJob(retained); emit();
      }
      const fresh=await detail(id);
      if (run===epoch && failure && state.route===route &&
          fresh.translation_recovery?.token===plan.token) {
        state.error=[403,429,503].includes(failure.status)?podcastError(failure):'Anfrage nicht bestätigt.';
      }
    } catch(error) {
      if (run===epoch && state.route===route && error.name!=='AbortError') {
        state.error=podcastError(error);
      }
    } finally {
      if (run===epoch) { state.pending.delete(key); rounds=0; poll(); emit(); }
    }
  }
  return {state, identity, activate, pause, load, recoverTranslation, recoveryPending, reconcile, refreshAll, preparation, directJobs, prepare, detail,
    importURL(url,source_language='de') { return mutation(`${session?.user?.id}:import:${url}`, '/v1/podcasts', {method:'POST',body:{url,source_language}}, saveJob); },
    subscribe(url) { return mutation(`${session?.user?.id}:subscribe`, '/v1/podcasts/subscriptions', {method:'POST',body:{url}}, value => value); },
    refresh(id) { return mutation(`${session?.user?.id}:refresh:${id}`, `/v1/podcasts/subscriptions/${apiID(id)}/refresh`, {method:'POST',body:{}}); },
    unsubscribe(id) { return mutation(`${session?.user?.id}:unsubscribe:${id}`, `/v1/podcasts/subscriptions/${apiID(id)}`, {method:'DELETE'}); },
    jobAction(id,action) {
      if (!['retry','cancel','delete'].includes(action)) throw new Error('Invalid action');
      invalidateReads(); stop();
      if (action === 'cancel') readRecoveryStopped = !state.jobs.some(job => job.id !== id && isActive(job));
      return mutation(`${session?.user?.id}:${action}:${id}`, `/v1/podcasts/${apiID(id)}${action === 'delete' ? '' : '/'+action}`, {method:action === 'delete'?'DELETE':'POST', ...(action === 'delete'?{}:{body:{}})}, value => { if (action === 'delete') state.jobs = state.jobs.filter(j => j.id !== id); else saveJob(value); return value; });
    },
    dispose() { pause(); identity(null); },
  };
}

export function apiID(id) { if (typeof id !== 'string' || !/^[A-Za-z0-9_-]{1,200}$/.test(id)) throw new Error('Invalid identifier'); return id; }
export function parsePodcastRoute(hash) {
  if (hash === '#podcasts') return {kind:'library'};
  const match = /^#podcasts\/(feed|job)\/([^/?]+)(?:\?episode=([^&/?]+))?$/.exec(hash);
  if (!match) return {kind:'invalid'};
  try {
    const id=apiID(decodeURIComponent(match[2]));
    if(match[3])return match[1]==='feed'?{kind:'feed',id,episodeID:apiID(decodeURIComponent(match[3]))}:{kind:'invalid'};
    return {kind:match[1],id};
  } catch { return {kind:'invalid'}; }
}
export const podcastRoute = (kind,id) => `#podcasts/${kind}/${encodeURIComponent(id)}`;
export const isActive = job => ['queued','fetching','transcribing','translating'].includes(job.state);
// Public evidence only: private summary work/checkpoints remain server-owned.
export function summaryAdmissionStopped(job) {
  if(job.state!=='failed'||job.error_code!=='provider_outcome_uncertain'||job.summary?.state!=='pending')return false;
  if(['summary_outcome_unknown','summary_invalid_output'].includes(job.summary.error_code))return false;
  const c=job.coverage,segments=job.segments;
  if(c&&(!Number.isInteger(c.recognized_segments)||c.recognized_segments<1||c.translated_segments!==c.recognized_segments))return false;
  if(segments?.length)return segments.every(s=>typeof s.text==='string'&&!!s.text.trim()&&typeof s.translation==='string'&&!!s.translation.trim());
  return !!c;
}
// Only the server can authorize recovery. Segment IDs are unrelated to positions.
export function translationRecovery(job) {
  const view=job?.translation_recovery;
  const validID=value=>typeof value==='string' && !!value.trim();
  if (!view || !['failed','canceled'].includes(job.state) || !validID(view.token) ||
      !Number.isInteger(view.continue_batches) || view.continue_batches<0 || view.continue_batches>8 ||
      (view.historical_uncertainty!==undefined && typeof view.historical_uncertainty!=='boolean') ||
      !Array.isArray(view.blocked)) return null;
  const total=Array.isArray(job.segments)?job.segments.length:job.coverage?.recognized_segments;
  if (!Number.isSafeInteger(total) || total<1) return null;
  const ids=new Set(), seen=new Set();
  for (const block of view.blocked) {
    const {batch_id:id,positions,cause}=block||{};
    if (!validID(id) || ids.has(id) || !validID(cause) || !Array.isArray(positions) || !positions.length || positions.length>64) return null;
    ids.add(id);
    let last;
    for (const pos of positions) {
      if (!Number.isSafeInteger(pos) || pos<0 || pos>=total || seen.has(pos) ||
          pos<=last || job.segments?.[pos]?.translation) return null;
      seen.add(pos);
      last=pos;
    }
  }
  const continueBatches=view.historical_uncertainty?0:view.continue_batches;
  return view.blocked.length || continueBatches ? {token:view.token,continueBatches,blocked:view.blocked} : null;
}

export function podcastRecovery(job) {
  const recovering=job.state==='queued' && new Date(job.recovery_at).valueOf()>0;
  const uncertain=!isActive(job) && (!!job.translation_pending || !!job.translation_recovery ||
    (job.error_code==='provider_outcome_uncertain' && !summaryAdmissionStopped(job)));
  const canRetry=['failed','canceled'].includes(job.state) && !uncertain && (job.attempts??0)<3;
  const canDelete=!isActive(job) && !uncertain && !job.deletion_prohibited;
  return {recovering,uncertain,canRetry,canDelete};
}
export function podcastError(error) {
  if (error.status === 401) return 'Deine Sitzung ist abgelaufen. Bitte erneut anmelden.';
  if (error.status === 429) {
    const reasons = {
      podcast_daily_limit: 'Alle 4 Podcast-Vorbereitungen für heute wurden verbraucht, auch fehlgeschlagene oder gelöschte. Zurücksetzung um 00:00 UTC. Das persönliche Übersetzungsbudget ist davon getrennt.',
      podcast_active_limit: 'Bereits 2 aktive Podcast-Vorbereitungen. Warte oder brich eine davon ab.',
      podcast_storage_limit: 'Bereits 30 Folgen gespeichert. Lösche eine nicht mehr benötigte inaktive Vorbereitung.',
      podcast_global_active_limit: 'Die Warteschlange ist voll. Bitte nach Abschluss laufender Vorbereitungen erneut versuchen.',
      podcast_global_storage_limit: 'Der Serverspeicher für Podcasts ist voll. Bitte die Administration kontaktieren.'
    };
    return reasons[error.code] || 'Zu viele Anfragen. Bitte später erneut versuchen.';
  }
  if (error.status === 400) return 'Diese Quelle ist nicht verfügbar. Nutze einen öffentlichen RSS-/Atom-Feed oder eine Folge mit direktem Audio, ohne Anmeldung oder signierte URL.';
  if (error.status === 403) return 'Anfrage nicht autorisiert. Bitte die Sitzung erneut prüfen.';
  if (error.status === 404) return 'Dieser Podcast ist nicht mehr verfügbar.';
  if (error.status === 409) return 'Aktion in diesem Zustand nicht möglich. Bitte aktualisieren.';
  if (error.status === 503) return 'Vorbereitung derzeit nicht verfügbar. Bitte Worker und persönliche ChatGPT-Verbindung im Konto prüfen.';
  return 'Podcasts konnten nicht geladen werden. Bitte erneut versuchen.';
}
export function reconcileDOM(target,next){
  for(const attr of [...target.attributes])if(!next.hasAttribute(attr.name)&&!(target.tagName==='DETAILS'&&attr.name==='open'))target.removeAttribute(attr.name);
  for(const attr of [...next.attributes])if(target.getAttribute(attr.name)!==attr.value)target.setAttribute(attr.name,attr.value);
  for(const key of ['onclick','onchange','onsubmit','ontoggle'])target[key]=next[key];
  if(target.tagName==='SELECT'){if(document.activeElement!==target)target.value=next.value;[...target.options].forEach((option,index)=>{if(next.options[index])option.textContent=next.options[index].textContent;});return;}
  if(['INPUT','TEXTAREA'].includes(target.tagName))return;
  if(target.tagName==='DETAILS'&&target.querySelector('form')){target.querySelector('summary').textContent=next.querySelector('summary').textContent;return;}
  const children=[...next.childNodes];
  children.forEach((child,index)=>{
   const key=child.nodeType===1&&(child.dataset.key||child.id);
   if(key){const match=[...target.children].find(el=>(el.dataset.key||el.id)===key);if(match&&match!==target.childNodes[index])target.insertBefore(match,target.childNodes[index]||null);}
   const old=target.childNodes[index];if(!old){target.append(child);return;}if(old.nodeType!==child.nodeType||old.nodeName!==child.nodeName||old.id!==child.id||(old.nodeType===1&&old.dataset.key!==child.dataset.key)){old.replaceWith(child);return;}if(child.nodeType===3){if(old.textContent!==child.textContent)old.textContent=child.textContent;}else reconcileDOM(old,child);});
  while(target.childNodes.length>children.length)target.lastChild.remove();
 }

// Artwork URLs carry a short version of the upstream artwork URL so the private
// one-day HTTP cache never serves a replaced cover. Covers that already loaded
// in this page render eagerly so re-renders paint from cache without a blink.
const loadedArtwork=new Set();
export function artworkSource(feedID,artworkURL,episodeID){
 let h=2166136261;for(const c of String(artworkURL||''))h=Math.imul(h^c.codePointAt(0),16777619)>>>0;
 const q=new URLSearchParams();if(episodeID)q.set('episode',apiID(episodeID));q.set('v',h.toString(36));
 return `/v1/podcasts/subscriptions/${apiID(feedID)}/artwork?${q}`;
}
export function artworkImage(img,src){
 img.decoding='async';img.loading=loadedArtwork.has(src)?'eager':'lazy';
 img.addEventListener('load',()=>loadedArtwork.add(img.getAttribute('src')));
 img.src=src;return img;
}