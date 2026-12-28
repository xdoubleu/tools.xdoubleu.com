import { JSDOM } from 'jsdom'
import { safeArticle } from '../lib/article.server'

const from = 'https://blog.example/posts/first'

const attacks = [
  '<script>steal()</script>',
  '<p onclick="steal()">x</p>',
  '<img src="x" onerror="steal()">',
  '<body onload="steal()"><p>x</p></body>',
  '<a href="javascript:steal()">x</a>',
  '<a href="java&#10;script:steal()">x</a>',
  '<a href=" &#1;javascript:steal()">x</a>',
  '<a href="data:text/html,<script>steal()</script>">x</a>',
  '<a href="vbscript:steal()">x</a>',
  '<a href="mailto:a@b.c">x</a>',
  '<a href="//[">x</a>',
  '<noscript><p title="</noscript><img src=x onerror=steal()>"></noscript>',
  '<svg><style><img src=x onerror=steal()></style></svg>',
  '<svg><a xlink:href="javascript:steal()"><text>x</text></a></svg>',
  '<svg><animate onbegin="steal()" attributeName="x"/></svg>',
  '<math><mtext><table><mglyph><style><img src=x onerror=steal()></style></table></math>',
  '<template><img src="x" onerror="steal()"></template>',
  '<iframe src="https://evil.example"></iframe>',
  '<iframe srcdoc="<script>steal()</script>"></iframe>',
  '<object data="https://evil.example"></object><embed src="https://evil.example">',
  '<base href="https://evil.example/"><p>x</p>',
  '<meta http-equiv="refresh" content="0;url=https://evil.example"><p>x</p>',
  '<link rel="stylesheet" href="https://evil.example/x.css"><p>x</p>',
  '<style>body { display: none }</style><p>x</p>',
  '<form action="/manage"><button name="intent" value="delete">x</button></form>',
  '<button form="mine" formaction="/manage">x</button>'
]

describe('safeArticle', () => {
  it.each(attacks)('leaves nothing that can do harm in %s', (attack) => {
    // As a browser reads it, which is with scripts turned on.
    const { document } = new JSDOM(`<main>${safeArticle(`<p>Text</p>${attack}`, from)}</main>`)
      .window
    const main = document.querySelector('main')
    expect(main?.textContent).toContain('Text')
    expect(document.body.children).toHaveLength(1)
    const banned = 'script, style, iframe, object, embed, base, link, meta, form'
    expect(main?.querySelectorAll(banned)).toHaveLength(0)
    for (const element of main?.querySelectorAll('*') ?? []) {
      for (const { name, value } of element.attributes) {
        expect(name).not.toMatch(/^(on.*|form|formaction|srcdoc)$/)
        if (/^(href|src|xlink:href)$/.test(name)) expect(value).toMatch(/^https?:\/\//)
      }
    }
  })

  it('keeps links and pictures that lead to a website, on the page or in the text', () => {
    expect(safeArticle('<p>x <a href="/a">a</a> <a href="#n">n</a></p>', from)).toBe(
      '<p>x <a href="https://blog.example/a">a</a> <a href="#n">n</a></p>'
    )
    const picture = 'data:image/gif;base64,R0lGODlhAQABAAAAACw='
    expect(safeArticle(`<p>x</p><img src="${picture}"><img src="b.png">`, from)).toBe(
      `<p>x</p><img src="${picture}"><img src="https://blog.example/posts/b.png">`
    )
    // An email has no address of its own.
    expect(safeArticle('<p>x <a href="/a">a</a></p>')).toBe('<p>x <a>a</a></p>')
  })
})
