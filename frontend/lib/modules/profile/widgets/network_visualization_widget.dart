import 'dart:math';

import 'package:flutter/material.dart';

import '../network_provider.dart';

class _Node {
  _Node({
    required this.id,
    required this.kind,
    required this.label,
    required this.sub,
    required this.x,
    required this.y,
    required this.r,
    this.fx,
    this.fy,
    this.load = 0.0,
  });

  final String id;
  final String kind;
  final String label;
  final String sub;
  double x;
  double y;
  final double r;
  double vx = 0;
  double vy = 0;
  final double? fx;
  final double? fy;
  final double load;
}

class _Edge {
  const _Edge({required this.a, required this.b, required this.kind});
  final String a;
  final String b;
  final String kind;
}

class _Spore {
  _Spore({
    required this.x,
    required this.y,
    required this.tx,
    required this.ty,
    required this.col,
    required this.speed,
  });
  
  final double x;
  final double y;
  final double tx;
  final double ty;
  final Color col;
  final double speed;
  double t = 0;
}

class NetworkVisualizationWidget extends StatefulWidget {
  const NetworkVisualizationWidget({
    super.key,
    required this.initialNodes,
    required this.initialEdges,
  });

  final List<NetworkNode> initialNodes;
  final List<NetworkEdge> initialEdges;

  @override
  State<NetworkVisualizationWidget> createState() => _NetworkVisualizationWidgetState();
}

class _NetworkVisualizationWidgetState extends State<NetworkVisualizationWidget> with SingleTickerProviderStateMixin {
  late AnimationController _controller;
  List<_Node> _nodes = [];
  List<_Edge> _edges = [];
  final List<_Spore> _spores = [];
  
  double _time = 0;
  int _settled = 0;
  double _width = 100;
  double _height = 100;
  _Node? _hovered;
  
  final Map<String, _Node> _nodeMap = {};
  
  final Random _random = Random();

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(vsync: this, duration: const Duration(days: 999))
      ..addListener(_simulationTick);
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(NetworkVisualizationWidget oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.initialNodes != oldWidget.initialNodes || widget.initialEdges != oldWidget.initialEdges) {
      if (_width > 0 && _height > 0) {
        _initGraph(_width, _height, force: true);
      }
    }
  }

  void _initGraph(double w, double h, {bool force = false}) {
    if (!force && _nodes.isNotEmpty && (_width - w).abs() < 10 && (_height - h).abs() < 10) return;
    
    _width = w;
    _height = h;
    final cx = w / 2;
    final cy = h / 2;
    
    final nodes = <_Node>[];
    _nodeMap.clear();

    // Collect connected node IDs — skip unconnected nodes to avoid O(n^2) blowup
    final connectedIds = <String>{};
    for (final e in widget.initialEdges) {
      connectedIds.add(e.a);
      connectedIds.add(e.b);
    }

    final visibleNodes = widget.initialNodes.where((n) =>
      n.kind == 'self' || connectedIds.contains(n.id.isEmpty ? '' : n.id)
    ).toList();

    for (int i = 0; i < visibleNodes.length; i++) {
       final n = visibleNodes[i];
       
       double x, y, r;
       double? fx, fy;
       double load = 0.0;
       
       if (n.kind == 'self') {
         x = cx; y = cy; r = 14; fx = cx; fy = cy;
       } else if (n.kind == 'follow') {
         final a = (i / visibleNodes.length) * pi * 2;
         final rad = min(w, h) * 0.28;
         x = cx + cos(a) * rad; y = cy + sin(a) * rad; r = 9;
       } else if (n.kind == 'relay') {
         final a = (i / visibleNodes.length) * pi * 2;
         final rad = min(w, h) * 0.36;
         x = cx + cos(a) * rad; y = cy + sin(a) * rad; r = 11;
         load = 0.2 + _random.nextDouble() * 0.7; // simulate relay load
       } else {
         final a = (i / visibleNodes.length) * pi * 2;
         final rad = min(w, h) * 0.44;
         x = cx + cos(a) * rad; y = cy + sin(a) * rad; r = 6;
       }
       
       final internalNode = _Node(
         id: n.id.isEmpty ? i.toString() : n.id,
         kind: n.kind,
         label: n.label,
         sub: n.sub,
         x: x, y: y, r: r,
         fx: fx, fy: fy,
         load: load,
       );
       
       nodes.add(internalNode);
       _nodeMap[internalNode.id] = internalNode;
    }

    final edges = <_Edge>[];
    for (final e in widget.initialEdges) {
      if (_nodeMap.containsKey(e.a) && _nodeMap.containsKey(e.b)) {
         edges.add(_Edge(a: e.a, b: e.b, kind: e.kind));
      }
    }

    setState(() {
      _nodes = nodes;
      _edges = edges;
      _settled = 0;
      _spores.clear();
      _controller.repeat();
    });
  }

  void _simulationTick() {
    _time += 0.016;
    
    const rep = 5000.0;
    const spr = 0.018;
    const damp = 0.75;
    const wall = 0.04;
    const cent = 0.0018;
    const rest = {'follow': 120.0, 'relay': 150.0, 'extended': 120.0};

    // Forces
    for (final n in _nodes) {
      if (n.fx != null) {
        n.x = n.fx!;
        n.y = n.fy!;
        continue;
      }
      double fx = 0, fy = 0;

      for (final m in _nodes) {
        if (m.id == n.id) continue;
        final dx = n.x - m.x;
        final dy = n.y - m.y;
        final dist2 = dx * dx + dy * dy + 0.01;
        final dist = sqrt(dist2);
        final minDist = (n.r + m.r) * 3.5;
        if (dist < minDist) {
          final f = rep / dist2;
          fx += (dx / dist) * f;
          fy += (dy / dist) * f;
        } else {
          final f = rep * 0.15 / dist2;
          fx += (dx / dist) * f;
          fy += (dy / dist) * f;
        }
      }

      for (final e in _edges) {
        final other = e.a == n.id ? _nodeMap[e.b] : e.b == n.id ? _nodeMap[e.a] : null;
        if (other == null) continue;
        final dx = other.x - n.x;
        final dy = other.y - n.y;
        final dist = sqrt(dx * dx + dy * dy) + 0.01;
        final rst = rest[e.kind] ?? 120.0;
        final f = (dist - rst) * spr;
        fx += (dx / dist) * f;
        fy += (dy / dist) * f;
      }

      final cx = _width / 2;
      final cy = _height / 2;
      fx += (cx - n.x) * cent;
      fy += (cy - n.y) * cent;

      final margin = n.r + 20;
      if (n.x < margin) fx += (margin - n.x) * wall * 8;
      if (n.x > _width - margin) fx -= (n.x - (_width - margin)) * wall * 8;
      if (n.y < margin) fy += (margin - n.y) * wall * 8;
      if (n.y > _height - margin) fy -= (n.y - (_height - margin)) * wall * 8;

      n.vx = (n.vx + fx) * damp;
      n.vy = (n.vy + fy) * damp;

      final speed = sqrt(n.vx * n.vx + n.vy * n.vy);
      final maxSpeed = _settled > 200 ? 1.5 : 6.0;
      if (speed > maxSpeed) {
        n.vx *= maxSpeed / speed;
        n.vy *= maxSpeed / speed;
      }

      n.x = max(n.r + 12, min(_width - n.r - 12, n.x + n.vx));
      n.y = max(n.r + 12, min(_height - n.r - 12, n.y + n.vy));
    }
    _settled++;

    // Spores
    for (int i = _spores.length - 1; i >= 0; i--) {
      final s = _spores[i];
      s.t += s.speed;
      if (s.t >= 1) _spores.removeAt(i);
    }

    if (_random.nextDouble() < 0.04 && _settled > 80) {
      final pool = _edges.where((e) => e.kind != 'extended').toList();
      if (pool.isNotEmpty) {
        final e = pool[_random.nextInt(pool.length)];
        final a = _nodeMap[e.a];
        final b = _nodeMap[e.b];
        if (a == null || b == null) {} else {
          final fwd = _random.nextBool();
          final col = e.kind == 'relay' 
              ? const Color.fromRGBO(210, 160, 60, 0.9) 
              : const Color.fromRGBO(150, 210, 90, 0.9);
              
          _spores.add(_Spore(
            x: fwd ? a.x : b.x,
            y: fwd ? a.y : b.y,
            tx: fwd ? b.x : a.x,
            ty: fwd ? b.y : a.y,
            col: col,
            speed: 0.005 + _random.nextDouble() * 0.007,
          ));
        }
      }
    }
    
    // Stop physics aggressively when settled to save battery
    if (_settled > 600 && _spores.isEmpty) {
      // Keep running slowly for pulse animation, but physics stabilize
    }
    
    setState(() {}); // redraw
  }

  void _onHover(Offset pos) {
    _Node? found;
    for (final n in _nodes) {
      final dx = n.x - pos.dx;
      final dy = n.y - pos.dy;
      if (sqrt(dx * dx + dy * dy) < n.r + 10) found = n;
    }
    if (_hovered?.id != found?.id) {
      setState(() {
        _hovered = found;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        if (constraints.maxWidth > 0 && constraints.maxHeight > 0) {
          WidgetsBinding.instance.addPostFrameCallback((_) {
            if (mounted) _initGraph(constraints.maxWidth, constraints.maxHeight);
          });
        }
        
        return Container(
          color: const Color(0xFF0A0C09),
          child: Stack(
            clipBehavior: Clip.none,
            children: [
              MouseRegion(
                onHover: (e) => _onHover(e.localPosition),
                onExit: (_) => setState(() => _hovered = null),
                child: GestureDetector(
                  onPanUpdate: (d) => _onHover(d.localPosition),
                  onTapDown: (d) => _onHover(d.localPosition),
                  onPanEnd: (_) => setState(() => _hovered = null),
                  onTapUp: (_) => setState(() => _hovered = null),
                  child: CustomPaint(
                    size: Size.infinite,
                    painter: _NetworkPainter(_nodes, _edges, _spores, _time, _hovered, _nodeMap),
                  ),
                ),
              ),
              
              // stats overlay
              Positioned(
                top: 14, right: 14,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    _StatChip('${_nodes.where((n) => n.kind != 'relay').length}', 'peers'),
                    const SizedBox(height: 5),
                    _StatChip('${_nodes.where((n) => n.kind == 'relay').length}', 'relays'),
                    const SizedBox(height: 5),
                    _StatChip('${_edges.length}', 'connections'),
                  ],
                ),
              ),
              
              // legend
              Positioned(
                bottom: 14, left: 14,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    _LegendItem(color: const Color(0xFF7AA35A), label: 'you', shadow: true),
                    const SizedBox(height: 6),
                    _LegendItem(color: const Color(0xFF4A7838), label: 'follows'),
                    const SizedBox(height: 6),
                    _LegendItem(color: const Color(0xFF2A4828), label: 'extended'),
                    const SizedBox(height: 6),
                    _LegendItem(color: const Color(0xFFC9933A), label: 'relay', isRelay: true),
                  ],
                ),
              ),

              // Title chip
              Positioned(
                top: 14, left: 14,
                child: Container(
                  padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 5),
                  decoration: BoxDecoration(
                    color: const Color.fromRGBO(20, 25, 18, 0.9),
                    border: Border.all(color: const Color.fromRGBO(100, 140, 70, 0.25), width: 0.5),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: const Text('mycelium network', style: TextStyle(color: Color(0xFF7AA35A), fontSize: 11, fontWeight: FontWeight.w500, letterSpacing: 0.5)),
                ),
              ),
              
              if (_hovered != null)
                Positioned(
                  left: min(_hovered!.x + 14, _width - 175),
                  top: max(8, _hovered!.y - 12),
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 7),
                    decoration: BoxDecoration(
                      color: const Color.fromRGBO(14, 18, 12, 0.97),
                      border: Border.all(color: const Color.fromRGBO(100, 140, 70, 0.4), width: 0.5),
                      borderRadius: BorderRadius.circular(8),
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(_hovered!.label, style: const TextStyle(color: Color(0xFFC8E8A8), fontSize: 11, fontWeight: FontWeight.w500)),
                        const SizedBox(height: 2),
                        Text(_hovered!.sub, style: const TextStyle(color: Color(0xFF5A7848), fontSize: 10)),
                        if (_hovered!.kind == 'relay')
                          Padding(
                            padding: const EdgeInsets.only(top: 3),
                            child: Text('load: ${(_hovered!.load * 100).round()}%', style: const TextStyle(color: Color(0xFFB8903A), fontSize: 10)),
                          ),
                        if (_hovered!.kind == 'self')
                          const Padding(
                            padding: EdgeInsets.only(top: 3),
                            child: Text('your node', style: TextStyle(color: Color(0xFF7AA35A), fontSize: 10)),
                          ),
                      ],
                    ),
                  ),
                ),
            ],
          ),
        );
      },
    );
  }
}

class _StatChip extends StatelessWidget {
  const _StatChip(this.value, this.label);
  final String value;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: const Color.fromRGBO(20, 25, 18, 0.9),
        border: Border.all(color: const Color.fromRGBO(100, 140, 70, 0.25), width: 0.5),
        borderRadius: BorderRadius.circular(8),
      ),
      child: RichText(
        text: TextSpan(
          style: const TextStyle(color: Color(0xFF5A8040), fontSize: 10),
          children: [
            TextSpan(text: '$value ', style: const TextStyle(color: Color(0xFF8AB860), fontWeight: FontWeight.w500)),
            TextSpan(text: label),
          ],
        ),
      ),
    );
  }
}

class _LegendItem extends StatelessWidget {
  const _LegendItem({required this.color, required this.label, this.shadow = false, this.isRelay = false});
  final Color color;
  final String label;
  final bool shadow;
  final bool isRelay;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Container(
          width: isRelay ? 10 : 9,
          height: isRelay ? 7 : 9,
          decoration: BoxDecoration(
            color: color,
            borderRadius: BorderRadius.circular(isRelay ? 3 : 4.5),
            boxShadow: shadow ? [BoxShadow(color: color.withOpacity(0.33), blurRadius: 6)] : null,
          ),
        ),
        const SizedBox(width: 7),
        Text(label, style: const TextStyle(color: Color(0xFF5A6854), fontSize: 10)),
      ],
    );
  }
}

class _NetworkPainter extends CustomPainter {
  _NetworkPainter(this.nodes, this.edges, this.spores, this.time, this.hovered, this.nodeMap);

  final List<_Node> nodes;
  final List<_Edge> edges;
  final List<_Spore> spores;
  final double time;
  final _Node? hovered;
  final Map<String, _Node> nodeMap;

  @override
  void paint(Canvas canvas, Size size) {
    // Draw edges
    for (final e in edges) {
      final a = nodeMap[e.a];
      final b = nodeMap[e.b];
      if (a == null || b == null) continue;
      final isHov = hovered?.id == a.id || hovered?.id == b.id;
      
      Color col;
      double strokeWidth;
      
      if (isHov) {
        col = e.kind == 'relay' ? const Color.fromRGBO(200, 150, 60, 0.85) : const Color.fromRGBO(140, 200, 80, 0.85);
        strokeWidth = 1.4;
      } else if (e.kind == 'relay') {
        col = const Color.fromRGBO(140, 100, 40, 0.35);
        strokeWidth = 0.7;
      } else if (e.kind == 'extended') {
        col = const Color.fromRGBO(50, 80, 35, 0.3);
        strokeWidth = 0.5;
      } else {
        col = const Color.fromRGBO(80, 130, 50, 0.5);
        strokeWidth = 0.9;
      }

      final paint = Paint()
        ..color = col
        ..strokeWidth = strokeWidth
        ..style = PaintingStyle.stroke;

      final mx = (a.x + b.x) / 2 + (a.y - b.y) * 0.15;
      final my = (a.y + b.y) / 2 + (b.x - a.x) * 0.15;

      final path = Path()
        ..moveTo(a.x, a.y)
        ..quadraticBezierTo(mx, my, b.x, b.y);
      canvas.drawPath(path, paint);
    }

    // Draw spores
    for (final s in spores) {
      final t = min(s.t, 1.0);
      final x = s.x + (s.tx - s.x) * t;
      final y = s.y + (s.ty - s.y) * t;
      final paint = Paint()
        ..color = s.col.withOpacity((1 - t) * 0.9);
      canvas.drawCircle(Offset(x, y), 2.5, paint);
    }

    // Draw nodes
    for (final n in nodes) {
      final isHov = hovered?.id == n.id;
      final pulse = sin(time * 1.4 + (n.id.hashCode % 100) * 0.1);

      if (n.kind == 'relay') {
        final sz = n.r + (isHov ? 3 : 0);
        final path = Path()
          ..moveTo(n.x, n.y - sz * 1.1)
          ..lineTo(n.x + sz * 0.85, n.y + sz * 0.65)
          ..lineTo(n.x - sz * 0.85, n.y + sz * 0.65)
          ..close();

        final loadColor = n.load > 0.8 ? const Color(0xFFA05020) : n.load > 0.6 ? const Color(0xFFC9933A) : const Color(0xFFA07828);
        canvas.drawPath(path, Paint()..color = isHov ? const Color(0xFFE8B845) : loadColor..style = PaintingStyle.fill);
        canvas.drawPath(path, Paint()..color = const Color.fromRGBO(200, 150, 60, 0.35)..strokeWidth = 0.5..style = PaintingStyle.stroke);

        canvas.drawCircle(
          Offset(n.x, n.y),
          sz + 5 + pulse * 2,
          Paint()..color = Color.fromRGBO(180, 130, 50, 0.08 + pulse * 0.04)..strokeWidth = 0.5..style = PaintingStyle.stroke,
        );
      } else {
        final r = n.r + (isHov ? 2 : 0);
        final col = n.kind == 'self' ? const Color(0xFF7AA35A) : n.kind == 'follow' ? const Color(0xFF4A7838) : const Color(0xFF2D5028);
        
        canvas.drawCircle(Offset(n.x, n.y), r, Paint()..color = col..style = PaintingStyle.fill);
        canvas.drawCircle(
          Offset(n.x, n.y), r,
          Paint()..color = n.kind == 'self' ? const Color.fromRGBO(160, 220, 100, 0.5) : const Color.fromRGBO(80, 130, 60, 0.3)
                 ..strokeWidth = 0.8..style = PaintingStyle.stroke,
        );

        if (n.kind == 'self') {
          for (int ring = 1; ring <= 2; ring++) {
            canvas.drawCircle(
              Offset(n.x, n.y),
              r + ring * 7 + pulse * 1.5,
              Paint()..color = Color.fromRGBO(122, 163, 90, 0.12 / ring)
                     ..strokeWidth = 0.6..style = PaintingStyle.stroke,
            );
          }
        } else if (isHov) {
          canvas.drawCircle(
            Offset(n.x, n.y),
            r + 5 + pulse,
            Paint()..color = const Color.fromRGBO(122, 163, 90, 0.25)
                   ..strokeWidth = 0.7..style = PaintingStyle.stroke,
          );
        }
      }

      final showLabel = n.kind == 'self' || n.kind == 'follow' || n.kind == 'relay' || isHov;
      if (showLabel) {
        final textStyle = TextStyle(
          color: n.kind == 'self' ? const Color(0xFFD8F0B8) : n.kind == 'relay' ? const Color(0xFFD8B870) : const Color(0xFF90B878),
          fontSize: n.kind == 'self' ? 10 : 9,
          fontWeight: n.kind == 'self' ? FontWeight.w500 : FontWeight.normal,
        );
        final textSpan = TextSpan(text: n.label, style: textStyle);
        final textPainter = TextPainter(text: textSpan, textDirection: TextDirection.ltr)..layout();
        textPainter.paint(canvas, Offset(n.x - textPainter.width / 2, n.y + n.r + 3)); // +3 instead of +12 to account for ascender
      }
    }
  }

  @override
  bool shouldRepaint(covariant _NetworkPainter old) => true; // Always repaint for animation
}
