import 'package:flutter/material.dart';

import '../../../shared/theme/app_theme.dart';

class RedditCommentWidget extends StatelessWidget {
  const RedditCommentWidget({
    super.key,
    required this.author,
    required this.content,
    required this.depth,
  });

  final String author;
  final String content;
  final int depth;

  @override
  Widget build(BuildContext context) {
    final int clampedDepth = depth.clamp(0, 4);
    final Color borderColor =
        Colors.primaries[clampedDepth % Colors.primaries.length];

    return Container(
      margin: EdgeInsets.only(left: clampedDepth * 12.0, top: 6, bottom: 6),
      padding: const EdgeInsets.only(left: 10),
      decoration: BoxDecoration(
        border: Border(left: BorderSide(color: borderColor, width: 3)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text('u/$author', style: Theme.of(context).textTheme.labelMedium),
          const SizedBox(height: 2),
          Text(content),
          const SizedBox(height: 4),
          Row(
            children: <Widget>[
              GestureDetector(
                onTap: () {
                  ScaffoldMessenger.of(context).showSnackBar(
                    SnackBar(
                      duration: const Duration(milliseconds: 600),
                      content: Text('Upvoted u/$author'),
                    ),
                  );
                },
                child: const Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(Icons.verified_outlined, size: 14, color: HyfaeColors.textDim),
                    SizedBox(width: 2),
                    Text('Rate', style: TextStyle(color: HyfaeColors.textDim, fontSize: 10)),
                  ],
                ),
              ),
              const SizedBox(width: 16),
              GestureDetector(
                onTap: () {
                  ScaffoldMessenger.of(context).showSnackBar(
                    SnackBar(
                      duration: const Duration(milliseconds: 600),
                      content: Text('Reply to u/$author'),
                    ),
                  );
                },
                child: const Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(Icons.reply, size: 14, color: HyfaeColors.textDim),
                    SizedBox(width: 2),
                    Text('Reply', style: TextStyle(color: HyfaeColors.textDim, fontSize: 10)),
                  ],
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
