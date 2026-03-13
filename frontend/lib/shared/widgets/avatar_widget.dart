import 'package:flutter/material.dart';

import '../theme/app_theme.dart';

class AvatarWidget extends StatelessWidget {
  const AvatarWidget({
    super.key,
    this.url,
    this.radius = 14.0,
    this.initials,
  });

  final String? url;
  final double radius;
  final String? initials;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: radius * 2,
      height: radius * 2,
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        color: HyfaeColors.spore,
        border: Border.all(color: HyfaeColors.borderActive, width: 1),
        image: url != null
            ? DecorationImage(
                image: NetworkImage(url!),
                fit: BoxFit.cover,
              )
            : null,
      ),
      child: url == null
          ? Center(
              child: Text(
                initials ?? '?',
                style: TextStyle(
                  color: HyfaeColors.accent,
                  fontSize: radius * 0.7,
                  fontWeight: FontWeight.w500,
                ),
              ),
            )
          : null,
    );
  }
}
