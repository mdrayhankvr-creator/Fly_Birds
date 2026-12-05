// A fake SMTP relay for the end-to-end tests.
//
// It runs in the test's own process and keeps whatever the backend hands it,
// so a test reads an emailed link or code exactly as a person would. Nothing
// real is emailed and no real mailbox is touched.
//
// Only what Go's net/smtp client needs, in the order it needs it. The stack
// must be started with SMTP_HOST pointed at the host running the test and
// SMTP_SECURITY=none, which is what deploy/m15b1.env does.

import { createServer } from 'node:net'

// startSink listens on port and returns the box of messages it has been
// given, with helpers to wait for one.
export async function startSink(port) {
  const messages = []
  const server = createServer(socket => {
    let buffer = ''
    let inData = false
    let body = ''
    socket.setEncoding('utf8')
    socket.write('220 sink.test ESMTP ready\r\n')
    socket.on('data', chunk => {
      if (inData) {
        body += chunk
        const end = body.indexOf('\r\n.\r\n')
        if (end < 0) return
        messages.push(body.slice(0, end))
        body = ''
        inData = false
        socket.write('250 2.0.0 queued\r\n')
        return
      }
      buffer += chunk
      let line
      while ((line = nextLine()) !== null) {
        const verb = line.split(' ')[0].toUpperCase()
        if (verb === 'EHLO') socket.write('250-sink.test\r\n250 8BITMIME\r\n')
        else if (verb === 'HELO') socket.write('250 sink.test\r\n')
        else if (verb === 'MAIL' || verb === 'RCPT' || verb === 'RSET' || verb === 'NOOP') socket.write('250 2.1.0 ok\r\n')
        else if (verb === 'DATA') { inData = true; socket.write('354 end with <CRLF>.<CRLF>\r\n'); body = buffer; buffer = ''; return }
        else if (verb === 'QUIT') { socket.write('221 2.0.0 bye\r\n'); socket.end() }
        else socket.write('502 5.5.1 not implemented\r\n')
      }
    })
    socket.on('error', () => socket.destroy())
    function nextLine() {
      const cut = buffer.indexOf('\r\n')
      if (cut < 0) return null
      const out = buffer.slice(0, cut)
      buffer = buffer.slice(cut + 2)
      return out
    }
  })
  await new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(port, '0.0.0.0', resolve)
  })
  console.log(`fake relay listening on 0.0.0.0:${port}`)

  const wait = async (predicate, timeout) => {
    const end = Date.now() + timeout
    while (Date.now() < end) {
      const found = predicate()
      if (found !== undefined && found !== null) return found
      await new Promise(resolve => setTimeout(resolve, 150))
    }
    return ''
  }

  return {
    messages,
    close: () => server.close(),
    // after waits for one more message than the count given, so each
    // request's own message is the one that is read.
    after: (had, timeout = 20000) => wait(() => (messages.length > had ? messages[messages.length - 1] : null), timeout),
    // addressedTo waits for a message whose To: header is this address,
    // among those that arrived after the count given. Two messages can go
    // out at once — a confirmation to a new address and a notice to the one
    // it replaced — and they do not arrive in a fixed order.
    addressedTo: (address, had, timeout = 20000) => wait(() => {
      const match = messages.slice(had).find(message => message.includes(`To: ${address}`))
      return match === undefined ? null : match
    }, timeout),
  }
}

// tokenIn pulls the token out of the first link in a message that starts
// with base and path, e.g. ('http://localhost:8121', '/verify-email?token=').
// Built with indexOf rather than a regular expression, because the base is a
// URL full of characters a pattern would have to escape.
export function tokenIn(message, base, path) {
  const marker = base + path
  const start = message.indexOf(marker)
  if (start < 0) return ''
  let raw = message.slice(start + marker.length)
  const cut = raw.search(/[\s"'<>]/)
  if (cut >= 0) raw = raw.slice(0, cut)
  try { return decodeURIComponent(raw) } catch { return raw }
}

// codeIn finds the 6-digit fallback code in a message: the first run of
// exactly six digits, which is what the confirmation email carries.
export function codeIn(message) {
  const match = message.match(/(?<!\d)\d{6}(?!\d)/)
  return match === null ? '' : match[0]
}
