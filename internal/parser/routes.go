package parser

import (
	"fmt"
	"strings"
)

func (p *parser) parseAppBlock() (*AppConfig, error) {
	line := p.line
	p.readIdent() // "app"
	p.skipWhitespaceAndComments()
	if !p.consume('{') {
		return nil, p.errf("expected '{' after 'app'")
	}

	cfg := &AppConfig{Line: line}
	for {
		p.skipWhitespaceAndComments()
		if p.eof() {
			return nil, p.errf("unterminated 'app' block")
		}
		if p.consume('}') {
			return cfg, nil
		}

		fieldLine := p.line
		key := p.readIdent()
		if key == "" {
			return nil, p.errf("expected field name inside 'app' block")
		}
		p.skipWhitespaceAndComments()

		if key == "head" {
			if !p.consume('(') {
				return nil, p.errf("expected '(' after 'head'")
			}
			for {
				p.skipWhitespaceAndComments()
				if p.eof() {
					return nil, p.errf("unterminated 'head (...)' block")
				}
				if p.consume(')') {
					break
				}
				if p.peek() != '<' {
					return nil, p.errf("expected HTML element '<...>' inside 'head (...)'")
				}
				el, err := p.parseElement()
				if err != nil {
					return nil, err
				}
				cfg.Head = append(cfg.Head, el)
			}
			continue
		}

		if !p.consume('=') {
			return nil, p.errf("expected '=' after %q in 'app' block", key)
		}
		p.skipWhitespaceAndComments()
		val, err := p.readQuotedString()
		if err != nil {
			return nil, err
		}

		switch key {
		case "lang":
			cfg.Lang = val
		case "title":
			cfg.Title = val
		case "titleTemplate":
			cfg.TitleTemplate = val
		case "src":
			cfg.Src = val
			cfg.SrcLine = fieldLine
		case "static":
			cfg.Static = val
			cfg.StaticLine = fieldLine
		case "transitions":
			cfg.Transitions = val
			cfg.TransitionsLine = fieldLine
		default:
			return nil, p.errf("unknown 'app' configuration field %q", key)
		}
	}
}

func (p *parser) parseRouteBlock(exported bool) (*RouteBlock, error) {
	line := p.line
	p.readIdent() // "routes"
	p.skipWhitespaceAndComments()

	name := ""
	if p.peek() != '{' {
		name = p.readIdent()
		if name == "" {
			return nil, p.errf("expected route block name or '{' after 'routes'")
		}
		p.skipWhitespaceAndComments()
	}
	if exported && name == "" {
		return nil, p.errf("expected name after 'export routes'")
	}

	layouts, keepAlive, guards, entries, err := p.parseRouteBody()
	if err != nil {
		return nil, err
	}
	return &RouteBlock{
		Exported:        exported,
		Name:            name,
		Layouts:         layouts,
		LayoutKeepAlive: keepAlive,
		Guards:          guards,
		Entries:         entries,
		Line:            line,
	}, nil
}

func (p *parser) parseRouteBody() (layouts []string, keepAlive map[string]int, guards []string, entries []RouteEntry, err error) {
	if !p.consume('{') {
		return nil, nil, nil, nil, p.errf("expected '{' to open routes block")
	}

	for {
		p.skipWhitespaceAndComments()
		if p.eof() {
			return nil, nil, nil, nil, p.errf("unterminated routes block")
		}
		if p.consume('}') {
			return layouts, keepAlive, guards, entries, nil
		}

		line := p.line
		if p.peek() == '"' {
			pattern, err := p.readQuotedString()
			if err != nil {
				return nil, nil, nil, nil, err
			}
			p.skipWhitespaceAndComments()

			switch {
			case p.peek() == '{':
				subLayouts, subKeepAlive, subGuards, children, err := p.parseRouteBody()
				if err != nil {
					return nil, nil, nil, nil, err
				}
				entries = append(entries, RouteEntry{
					Kind:            RouteGroup,
					Pattern:         pattern,
					Layouts:         subLayouts,
					LayoutKeepAlive: subKeepAlive,
					Guards:          subGuards,
					Children:        children,
					Line:            line,
				})
			case p.consumeString("->"):
				p.skipWhitespaceAndComments()
				target, err := p.readQualifiedIdent()
				if err != nil {
					return nil, nil, nil, nil, err
				}
				entries = append(entries, RouteEntry{
					Kind:    RouteTarget,
					Pattern: pattern,
					Target:  target,
					Line:    line,
				})
			case p.consumeString("=>"):
				p.skipWhitespaceAndComments()
				target, err := p.readQuotedString()
				if err != nil {
					return nil, nil, nil, nil, err
				}
				entries = append(entries, RouteEntry{
					Kind:    RouteRedirect,
					Pattern: pattern,
					Target:  target,
					Line:    line,
				})
			default:
				return nil, nil, nil, nil, p.errf("expected '->', '=>', or '{' after route pattern %q", pattern)
			}
			continue
		}

		ident := p.readIdent()
		if ident == "" {
			return nil, nil, nil, nil, p.errf("unexpected character %q in routes block", p.peek())
		}
		p.skipWhitespaceAndComments()

		switch ident {
		case "layout":
			target, err := p.readQualifiedIdent()
			if err != nil {
				return nil, nil, nil, nil, fmt.Errorf("layout: %w", err)
			}
			p.skipWhitespaceAndComments()
			kaLimit, hasKA, err := p.parseOptionalKeepAlive()
			if err != nil {
				return nil, nil, nil, nil, err
			}
			p.skipWhitespaceAndComments()
			if p.peek() == '{' {
				subLayouts, subKeepAlive, subGuards, children, err := p.parseRouteBody()
				if err != nil {
					return nil, nil, nil, nil, err
				}
				mergedKA := mergeKeepAliveMaps(subKeepAlive, target, kaLimit, hasKA)
				entries = append(entries, RouteEntry{
					Kind:            RouteGroup,
					Layouts:         append([]string{target}, subLayouts...),
					LayoutKeepAlive: mergedKA,
					Guards:          subGuards,
					Children:        children,
					Line:            line,
				})
			} else {
				layouts = append(layouts, target)
				if hasKA {
					if keepAlive == nil {
						keepAlive = make(map[string]int)
					}
					keepAlive[target] = kaLimit
				}
			}
		case "guard":
			target, err := p.readQualifiedIdent()
			if err != nil {
				return nil, nil, nil, nil, fmt.Errorf("guard: %w", err)
			}
			p.skipWhitespaceAndComments()
			if p.peek() == '{' {
				subLayouts, subKeepAlive, subGuards, children, err := p.parseRouteBody()
				if err != nil {
					return nil, nil, nil, nil, err
				}
				entries = append(entries, RouteEntry{
					Kind:            RouteGroup,
					Layouts:         subLayouts,
					LayoutKeepAlive: subKeepAlive,
					Guards:          append([]string{target}, subGuards...),
					Children:        children,
					Line:            line,
				})
			} else {
				guards = append(guards, target)
			}
		case "_":
			if !p.consumeString("->") {
				return nil, nil, nil, nil, p.errf("expected '->' after '_' fallback route")
			}
			p.skipWhitespaceAndComments()
			target, err := p.readQualifiedIdent()
			if err != nil {
				return nil, nil, nil, nil, err
			}
			entries = append(entries, RouteEntry{
				Kind:   RouteFallback,
				Target: target,
				Line:   line,
			})
		default:
			return nil, nil, nil, nil, p.errf("unexpected directive %q inside routes block", ident)
		}
	}
}

func (p *parser) parseOptionalKeepAlive() (int, bool, error) {
	savedPos, savedLine := p.pos, p.line
	word := p.readIdent()
	if word != "keepAlive" {
		p.pos, p.line = savedPos, savedLine
		return 0, false, nil
	}
	p.skipWhitespaceAndComments()
	if !p.consume('(') {
		return DefaultKeepAliveMax, true, nil
	}
	p.skipWhitespaceAndComments()
	if p.consume(')') {
		return DefaultKeepAliveMax, true, nil
	}
	start := p.pos
	for !p.eof() && p.peek() != ')' && p.peek() != '\n' {
		p.advance()
	}
	raw := strings.TrimSpace(p.src[start:p.pos])
	if !p.consume(')') {
		return 0, false, p.errf("expected ')' to close keepAlive(...)")
	}
	if raw == "" {
		return DefaultKeepAliveMax, true, nil
	}
	n := 0
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, false, p.errf("layout keepAlive capacity %q must be a positive integer", raw)
		}
		n = n*10 + int(raw[i]-'0')
	}
	if n <= 0 {
		return 0, false, p.errf("layout keepAlive capacity must be greater than 0, got %d", n)
	}
	return n, true, nil
}

func mergeKeepAliveMaps(base map[string]int, target string, limit int, has bool) map[string]int {
	if !has && len(base) == 0 {
		return nil
	}
	out := make(map[string]int, len(base)+1)
	for k, v := range base {
		out[k] = v
	}
	if has {
		out[target] = limit
	}
	return out
}

func (p *parser) readQualifiedIdent() (string, error) {
	first := p.readIdent()
	if first == "" {
		return "", p.errf("expected identifier")
	}
	var b strings.Builder
	b.WriteString(first)
	for p.consume('.') {
		part := p.readIdent()
		if part == "" {
			return "", p.errf("expected identifier after '.'")
		}
		b.WriteByte('.')
		b.WriteString(part)
	}
	return b.String(), nil
}
