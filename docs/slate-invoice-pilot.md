# Slate QR invoice pilot

The signage page is a preview and inquiry, not checkout. Keep paid sales closed until the offer terms and physical sample have been confirmed. The initial paid pilot is one 4×4 slate without a stand; treat all other requests as inquiries.

## Request and proof

1. Reply to the inquiry and assign an order reference that does not contain a customer name or email address.
2. Record the destination URL, title, font, size, private U.S. shipping address, and any logo in the business's access-restricted order records under that reference. Arrange a private transfer for a logo; the website does not upload or retain it. Do not put artwork, customer details, or the URL into a public ticket or public file.
3. Prepare a private proof. Confirm the destination, artwork, quantity, item price, shipping cost and address, lead time, applicable tax, refund terms, currency, and total with the buyer. Keep their approval with the same reference. Do not engrave an unapproved proof.
4. If terms or the proof change, obtain approval again before requesting payment.

## Invoice and fulfillment

1. Create a hosted Stripe invoice for the approved total. Associate its identifier with the order reference in the private record. Send it to the buyer using the approved private communication channel.
2. Verify the linked invoice in Stripe is paid and its amount and currency match the approved total before starting production. An issued, open, void, failed, mismatched, or otherwise unpaid invoice is not authorization to produce.
3. Engrave the approved design. Verify the finished code scans to the agreed URL, then record the result, U.S. shipping address, shipment, and tracking against the same reference.
4. Send the buyer a confirmation with the shipment and tracking information. Retain only what is needed for fulfillment and applicable recordkeeping.

## Launch checks

The stated pilot price is $25 for one 4×4 slate without a stand. Blank stock is readily replenished. The stated offer uses USPS Priority Mail flat-rate padded envelopes (12.5 × 9.5 inches), U.S. destinations only, shipment within three business days (Monday–Saturday), counting from the day received, refunds only for misprints or broken items, and no sales tax collected. Confirm applicable tax obligations before offering payment; do not assume that the stated tax treatment is legally sufficient. Confirm current availability, shipping cost, and the buyer’s eligible private U.S. address before invoicing. The maker expects to make the sample within three business days and reports access to both an iPhone and an Android phone. Test the finished 4×4 engraving, including the longest offered URL, in ordinary lighting with both cameras. Each must read the exact destination. Verify a clear four-module quiet zone, sufficient contrast, and readable polarity on the actual slate; a screen preview or a printed sample is not proof of engraving quality.

Rehearse the request, private proof approval, realistic payable test-mode Stripe invoice, paid-status verification, operator handoff, simulated shipment and tracking under the same private reference, and buyer confirmation with disposable data. Inspect the hosted invoice link and its paid state directly, separately from the buyer confirmation. Record the actual result of each step. A test-mode invoice is not a production payment; do not use real buyer information or open sales as part of this rehearsal. The historical one-cent checkout fixture is below Stripe's USD minimum and is not an invoice rehearsal.

Stripe documents that [test-mode invoice send requests do not send email](https://docs.stripe.com/api/invoices/send), even when an `invoice.sent` event is emitted. A local capture or an event is not evidence that Stripe or Mailgun delivered a message. Record any untested provider delivery separately in the release handoff; do not switch to a live payment to close this gap.
