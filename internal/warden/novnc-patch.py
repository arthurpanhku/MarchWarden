# Patch noVNC's keyboard target and serialize clipboard transfers.
# The resulting rfb.js retains noVNC's MPL-2.0 license header.
from pathlib import Path
import sys

root = Path(sys.argv[1]) if len(sys.argv) > 1 else Path('/usr/share/novnc')
path = root / 'core/rfb.js'
source = path.read_text()
original = path.with_name('rfb.warden-original.js')
if 'wardenPasteText(text)' in source:
    if not original.exists():
        raise SystemExit('Restore the package rfb.js before applying a new clipboard patch')
    source = original.read_text()
else:
    original.write_text(source)
ui = root / 'app/ui.js'
u = ui.read_text() if ui.exists() else ''
u = u.replace('warden=2', 'warden=3')
u = u.replace('"../core/rfb.js"', '"../core/rfb.js?warden=3"')
page = root / 'vnc.html'
h = (page.read_text() if page.exists() else '').replace('warden=2', 'warden=3').replace('"./app/ui.js"', '"./app/ui.js?warden=3"')
h = h.replace('src="warden-clipboard.js"', 'src="warden-clipboard.js?warden=3"')

def replace_once(old, new):
    global source
    if source.count(old) != 1:
        raise SystemExit('Unsupported noVNC version: MarchWarden input/clipboard patch did not apply')
    source = source.replace(old, new)

# Keep noVNC's key tracking and focus lifecycle when the workbench supplies an
# editable host target for IME. Legacy viewers continue to use the canvas.
replace_once('''    focus(options) {
        this._canvas.focus(options);
    }

    blur() {
        this._canvas.blur();
    }''', '''    wardenSetKeyboardTarget(target) {
        this._keyboard.ungrab();
        this._wardenKeyboardTarget = target || this._canvas;
        this._keyboard = new Keyboard(this._wardenKeyboardTarget);
        this._keyboard.onkeyevent = this._handleKeyEvent.bind(this);
        if (this._rfbConnectionState === 'connected' && !this._viewOnly) {
            this._keyboard.grab();
        }
        // The host's Option key may have been translated to Mode_switch or
        // ISO_Level3_Shift. Release the exact key noVNC pressed, once.
        const keyboard = this._keyboard;
        return code => {
            const sym = keyboard._keyDownList[code];
            if (sym == null) return;
            keyboard._sendKeyEvent(sym, code, false);
            return sym;
        };
    }

    focus(options) {
        (this._wardenKeyboardTarget || this._canvas).focus(options);
    }

    blur() {
        (this._wardenKeyboardTarget || this._canvas).blur();
    }''')

replace_once('    clipboardPasteFrom(text) {', '''    // MarchWarden: serialize the clipboard notification, data transfer and paste.
    // A server fence confirms it has processed the provided clipboard data.
    _wardenQueueInput(action) {
        const result = (this._wardenInputChain || Promise.resolve()).then(action);
        this._wardenInputChain = result;
        const clear = () => {
            if (this._wardenInputChain === result) this._wardenInputChain = null;
        };
        // A failed text transfer also cancels keys/clicks already queued behind
        // it, so an Enter cannot submit a form with the committed text missing.
        result.then(clear, clear);
        return result;
    }

    wardenRunInput(action, composition) {
        if (composition?.mode !== 'update' || !composition.session)
            return this._wardenQueueInput(() => this._wardenRunInput(action));

        // Preedit messages replace the whole text and selection. While a
        // fence is pending, only the newest snapshot at the queue tail is
        // needed. A key, click, new session or started request ends the batch.
        const pending = this._wardenPreedit;
        if (pending?.session === composition.session && pending.result === this._wardenInputChain) {
            pending.action = action;
            return pending.result;
        }
        const entry = { session: composition.session, action };
        this._wardenPreedit = entry;
        const clear = () => {
            if (this._wardenPreedit === entry) this._wardenPreedit = null;
        };
        entry.result = this._wardenQueueInput(() => this._wardenRunInput(() => {
            clear();
            return entry.action();
        }));
        entry.result.catch(clear);
        return entry.result;
    }

    async _wardenRunInput(action) {
        if (this._rfbConnectionState !== 'connected' || this._viewOnly || !this._supportsFence)
            throw new Error('Input transport is not ready');
        // Flush preceding VNC clicks/keys before a browser text insertion.
        await new Promise((resolve, reject) => {
            const id = 'warden-input-' + (this._wardenInputSequence = (this._wardenInputSequence || 0) + 1);
            const timer = setTimeout(() => {
                this._wardenInputFence = null;
                reject(new Error('Input fence timed out'));
            }, 4000);
            this._wardenInputFence = { id, timer, resolve };
            RFB.messages.clientFence(this._sock, (1 << 31) | 1, id);
        });
        if (this._rfbConnectionState !== 'connected') throw new Error('Input disconnected');
        // These operations keep the current queue position. Queuing a new
        // paste from inside the action would wait for the action itself.
        return action((...key) => this._wardenSendKey(...key), text => this._wardenPasteText(text));
    }

    wardenPasteContent(content, pasteImage, valid, pasteText) {
        // Reserve the queue before asynchronous host clipboard/image decoding.
        // Keep a rejection handler attached even if an earlier input fails.
        const pending = Promise.resolve(content).then(value => ({value}), error => ({error}));
        return this._wardenQueueInput(async () => {
            const {value, error} = await pending;
            if (error) throw error;
            if (!valid()) throw new Error('Input target changed');
            if (value.png || value.files || value.fileSelection) return this._wardenRunInput(() => pasteImage(value));
            if (pasteText) return this._wardenRunInput(() => pasteText(value.text || ''));
            return this._wardenPasteText(value.text || '');
        });
    }

    wardenPasteText(text) {
        return this._wardenQueueInput(() => this._wardenPasteText(text));
    }

    _wardenPasteText(text) {
        return new Promise((resolve, reject) => {
            if (this._rfbConnectionState !== 'connected' || this._viewOnly ||
                !this._supportsFence ||
                !this._clipboardServerCapabilitiesActions[extendedClipboardActionNotify] ||
                !this._clipboardServerCapabilitiesActions[extendedClipboardActionProvide]) {
                reject(new Error('Clipboard transport is not ready'));
                return;
            }
            const id = 'warden-paste-' + (this._wardenPasteSequence = (this._wardenPasteSequence || 0) + 1);
            // Reaching the timeout means no X client ever received the data
            // (or the connection stalled), so the text is not in the guest and
            // queued input behind it is dropped rather than sent without it.
            const timer = setTimeout(() => {
                if (this._wardenPasteJob?.id === id) this._wardenPasteJob = null;
                reject(new Error('Remote application did not accept the paste'));
            }, 4000);
            // Xvnc asks for the data only when an X client reads the clipboard,
            // which is usually the application handling the paste. Once the
            // server has the announcement, paste; the request that follows is
            // answered with this text by noVNC. A guest clipboard watcher may
            // read first: Xvnc then keeps the data and serves the paste itself
            // without asking again, so a provide before Ctrl+V is remembered.
            this._wardenPasteJob = {id, timer, resolve, phase: 'announce', provided: false};
            this.clipboardPasteFrom(text);
            RFB.messages.clientFence(this._sock, (1 << 31) | 1, id);
        });
    }

    _wardenPasteKeys() {
        // Punctuation can commit while Shift is still physically held.
        // Paste with a plain Ctrl+V, then restore the wire modifiers;
        // queued host key releases will follow in their normal order.
        const modifiers = [...(this._wardenModifiers || [])];
        for (const [code, sym] of modifiers) this._wardenSendKey(sym, code, false);
        this._wardenSendKey(0xffe3, 'ControlLeft', true);
        this._wardenSendKey(0x76, 'KeyV', true);
        this._wardenSendKey(0x76, 'KeyV', false);
        this._wardenSendKey(0xffe3, 'ControlLeft', false);
        for (const [code, sym] of modifiers) this._wardenSendKey(sym, code, true);
    }

    clipboardPasteFrom(text) {''')

replace_once('''    sendKey(keysym, code, down) {
        if (this._rfbConnectionState''', '''    sendKey(keysym, code, down) {
        if (this._wardenInputChain) {
            const queued = this._wardenQueueInput(() => this._wardenSendKey(keysym, code, down));
            // A failed transfer cancels later input, but the guest may
            // already be holding a modifier pressed before the transfer.
            if (down === false && keysym) queued.catch(() => {
                if (this._wardenModifiers?.get(code) === keysym) {
                    this._wardenSendKey(keysym, code, false);
                }
            });
            return;
        }
        this._wardenSendKey(keysym, code, down);
    }

    _wardenSendKey(keysym, code, down) {
        if (this._rfbConnectionState''')
replace_once('''            this.sendKey(keysym, code, true);
            this.sendKey(keysym, code, false);''', '''            this._wardenSendKey(keysym, code, true);
            this._wardenSendKey(keysym, code, false);''')
replace_once('''        const scancode = XtScancode[code];''', '''        // Track modifiers when they actually reach the wire, including keys
        // waiting behind text transfers. Host key state may already be newer.
        if ((keysym >= 0xffe1 && keysym <= 0xffee) ||
            keysym === KeyTable.XK_Mode_switch || keysym === KeyTable.XK_ISO_Level3_Shift) {
            this._wardenModifiers ||= new Map();
            if (down) this._wardenModifiers.set(code, keysym);
            else this._wardenModifiers.delete(code);
        }
        const scancode = XtScancode[code];''')
# WebKit on macOS fills MouseEvent.buttons from the hardware state when it
# handles the event ([NSEvent pressedMouseButtons]), not from the event: a
# quick tap or a synthesized click reads 0 on mousedown, and a release handled
# late can still read the button as held. noVNC would then send no press, or
# no release. The event's own button is reliable, so apply that transition.
replace_once('''        let bmask = RFB._convertButtonMask(ev.buttons);

        let down = ev.type == 'mousedown';''', '''        let bmask = RFB._convertButtonMask(ev.buttons);
        const wardenButton = [1, 4, 2, 8, 16][ev.button];
        let wardenReorderedTap = false;
        if (wardenButton && ev.type === 'mousedown') {
            // WebKit bug 219670: with an input method active, a trackpad tap
            // can reach the page as mouseup, then mousedown. That press has
            // already been released (buttons lacks it) and no mouseup follows,
            // so the guest would hold the button and turn moves into a drag.
            // Measure when the page handles the events: WebKit stamps each
            // with its native time, so the late press has the earlier stamp.
            const last = this._wardenLastMouseUp;
            const gap = last && last.button === ev.button ? performance.now() - last.time : NaN;
            wardenReorderedTap = !(ev.buttons & wardenButton) && gap >= 0 && gap <= 30;
            bmask |= RFB._convertButtonMask(wardenButton);
        } else if (wardenButton && ev.type === 'mouseup') {
            this._wardenLastMouseUp = { button: ev.button, time: performance.now() };
            bmask &= ~RFB._convertButtonMask(wardenButton);
        }

        let down = ev.type == 'mousedown';''')
# Complete a reordered tap as a click. It takes no pointer capture: no mouseup
# will come to release it, and the capture element would swallow the next press.
replace_once('''                if (down) {
                    setCapture(this._canvas);
                }
                this._handleMouseButton(pos.x, pos.y, bmask);
                break;''', '''                if (down && !wardenReorderedTap) {
                    setCapture(this._canvas);
                }
                this._handleMouseButton(pos.x, pos.y, bmask);
                if (wardenReorderedTap) {
                    this._handleMouseButton(pos.x, pos.y, bmask & ~RFB._convertButtonMask(wardenButton));
                }
                break;''')
replace_once('''    _sendMouse(x, y, mask) {''', '''    _sendMouse(x, y, mask) {
        if (this._wardenInputChain) {
            this._wardenQueueInput(() => this._wardenSendMouse(x, y, mask));
            return;
        }
        this._wardenSendMouse(x, y, mask);
    }

    _wardenSendMouse(x, y, mask) {''')
provide = 'RFB.messages.extendedClipboardProvide(this._sock, [extendedClipboardFormatText], [this._clipboardText]);'
replace_once(provide, provide + '''
                        const wardenPaste = this._wardenPasteJob;
                        if (wardenPaste?.phase === 'announce') {
                            wardenPaste.provided = true;
                        } else if (wardenPaste?.phase === 'pasted') {
                            // The application read the paste: confirm the
                            // server has the data before later input follows.
                            wardenPaste.phase = 'keys';
                            RFB.messages.clientFence(this._sock, (1 << 31) | 1, wardenPaste.id + '-keys');
                        }''')
replace_once('''        if (!(flags & (1<<31))) {
            return this._fail("Unexpected fence response");
        }''', '''        if (!(flags & (1<<31))) {
            const input = this._wardenInputFence;
            if (input && payload === input.id) {
                clearTimeout(input.timer);
                this._wardenInputFence = null;
                input.resolve();
                return true;
            }
            if (payload.startsWith('warden-input-')) return true;
            const job = this._wardenPasteJob;
            if (job && job.phase === 'announce' && payload === job.id) {
                this._wardenPasteKeys();
                if (job.provided) {
                    // The server already holds the data and answers the
                    // application's read itself: confirm the keys arrived.
                    job.phase = 'keys';
                    RFB.messages.clientFence(this._sock, (1 << 31) | 1, job.id + '-keys');
                } else {
                    job.phase = 'pasted';
                }
                return true;
            }
            if (job && job.phase === 'keys' && payload === job.id + '-keys') {
                clearTimeout(job.timer);
                // An application may still be inserting the data it received.
                // Replacing the clipboard at once can lose that paste, so a
                // following text transfer waits briefly.
                job.phase = 'settle';
                setTimeout(() => {
                    if (this._wardenPasteJob === job) this._wardenPasteJob = null;
                    job.resolve();
                }, 150);
                return true;
            }
            // A late acknowledgement after a timeout must not disconnect.
            if (payload.startsWith('warden-paste-')) return true;
            return this._fail("Unexpected fence response");
        }''')
path.write_text(source)
if ui.exists(): ui.write_text(u)
if page.exists(): page.write_text(h)
