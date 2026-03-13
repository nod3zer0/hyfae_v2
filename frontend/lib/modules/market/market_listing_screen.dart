import 'package:flutter/material.dart';

class MarketListingScreen extends StatelessWidget {
  const MarketListingScreen({super.key, required this.listingId});

  final String listingId;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Listing')),
      body: Center(child: Text('Listing $listingId')),
    );
  }
}
