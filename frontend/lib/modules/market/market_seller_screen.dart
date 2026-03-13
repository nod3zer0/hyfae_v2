import 'package:flutter/material.dart';

class MarketSellerScreen extends StatelessWidget {
  const MarketSellerScreen({super.key, required this.sellerPubkey});

  final String sellerPubkey;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Seller')),
      body: Center(child: Text('Seller $sellerPubkey')),
    );
  }
}
