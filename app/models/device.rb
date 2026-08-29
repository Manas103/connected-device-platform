require "openssl"

class Device < ApplicationRecord
  has_many :audit_logs

  ENVELOPE_TTL_SECONDS = 30

  validates :name, presence: true
  validates :external_id, presence: true, uniqueness: true

  before_validation :generate_identity, on: :create

  # Builds a signed command envelope: the counter is this device's monotonic
  # sequence (persisted so a restart cannot reissue an old counter value), the
  # expiry is short-lived, and the signature binds device, command, counter and
  # expiry together so that changing any one of them invalidates it.
  #
  # This mirrors the enrolled per-device key used to verify Tesla's own signed
  # vehicle commands: the key never leaves the backend/device pair, and the
  # signature is the only thing that crosses the wire.
  def build_envelope!(command:)
    with_lock do
      counter = increment!(:last_issued_counter).last_issued_counter
      expires_at = Time.current.to_i + ENVELOPE_TTL_SECONDS
      {
        device_id: external_id,
        command: command,
        counter: counter,
        expires_at: expires_at,
        signature: self.class.sign(secret_key: secret_key, device_id: external_id,
                                    command: command, counter: counter, expires_at: expires_at)
      }
    end
  end

  # secret_key is stored and transmitted as a hex string (the same encoding
  # the Go device agent's keys file uses), so it is decoded to raw bytes
  # before use here. The first version of this method signed with the hex
  # string's own ASCII bytes as the key; that verified fine against itself in
  # every Rails-only test, but Rails and the independently-provisioned Go
  # agent disagreed on every real envelope, because Go decodes the hex before
  # using it as an HMAC key and Rails was not. Caught by the interop smoke
  # test in docs/interop_smoke_test.txt, not by either side's own unit tests,
  # which is exactly why that manual cross-language check earns its place.
  def self.sign(secret_key:, device_id:, command:, counter:, expires_at:)
    raw_key = [secret_key].pack("H*")
    OpenSSL::HMAC.hexdigest("SHA256", raw_key, canonical_message(device_id, command, counter, expires_at))
  end

  def self.canonical_message(device_id, command, counter, expires_at)
    "#{device_id}|#{command}|#{counter}|#{expires_at}"
  end

  private

  def generate_identity
    self.external_id ||= "dev_#{SecureRandom.hex(8)}"
    self.secret_key ||= SecureRandom.hex(32)
  end
end
