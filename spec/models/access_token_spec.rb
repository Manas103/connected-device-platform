require "rails_helper"

RSpec.describe AccessToken, type: :model do
  let(:app) { Application.register!(name: "Fleet Console").first }

  it "issues a token whose plaintext is never stored" do
    token, plaintext = AccessToken.issue!(application: app, scopes: %w[device:read])
    expect(token.token_digest).to eq(AccessToken.digest(plaintext))
    expect(token.token_digest).not_to eq(plaintext)
  end

  it "authenticates only the exact issued plaintext" do
    _token, plaintext = AccessToken.issue!(application: app, scopes: %w[device:read])
    expect(AccessToken.authenticate(plaintext)).to be_present
    expect(AccessToken.authenticate("#{plaintext}x")).to be_nil
  end

  it "rejects unknown scopes at creation" do
    expect {
      AccessToken.issue!(application: app, scopes: %w[device:read wire_money])
    }.to raise_error(ActiveRecord::RecordInvalid)
  end

  it "treats a revoked token as inactive even before expiry" do
    token, plaintext = AccessToken.issue!(application: app, scopes: %w[device:read])
    token.revoke!
    expect(AccessToken.authenticate(plaintext)).to be_nil
  end

  it "treats an expired token as inactive even if never revoked" do
    token, plaintext = AccessToken.issue!(application: app, scopes: %w[device:read], ttl_seconds: -1)
    expect(token).not_to be_active
    expect(AccessToken.authenticate(plaintext)).to be_nil
  end

  it "reports exactly the scopes it was issued, not more" do
    token, _plaintext = AccessToken.issue!(application: app, scopes: %w[device:read console:read])
    expect(token.has_scope?("device:read")).to be true
    expect(token.has_scope?("device:command")).to be false
  end
end
