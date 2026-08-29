require "rails_helper"

RSpec.describe Device, type: :model do
  let(:device) { Device.create!(name: "Model Y VIN 7SAY...") }

  it "generates a unique identity and secret key on creation" do
    other = Device.create!(name: "Model 3 VIN 5YJ...")
    expect(device.external_id).not_to eq(other.external_id)
    expect(device.secret_key).not_to eq(other.secret_key)
  end

  it "issues envelopes with a strictly increasing counter" do
    e1 = device.build_envelope!(command: "unlock")
    e2 = device.build_envelope!(command: "lock")
    expect(e2[:counter]).to eq(e1[:counter] + 1)
  end

  it "signs each envelope so that changing any field invalidates the signature" do
    envelope = device.build_envelope!(command: "unlock")
    expected = Device.sign(secret_key: device.secret_key, device_id: envelope[:device_id],
                            command: envelope[:command], counter: envelope[:counter],
                            expires_at: envelope[:expires_at])
    expect(envelope[:signature]).to eq(expected)

    tampered = Device.sign(secret_key: device.secret_key, device_id: envelope[:device_id],
                            command: "unlock_trunk", counter: envelope[:counter],
                            expires_at: envelope[:expires_at])
    expect(tampered).not_to eq(envelope[:signature])
  end

  it "persists the counter across reloads so a restart cannot rewind it" do
    device.build_envelope!(command: "unlock")
    device.build_envelope!(command: "lock")
    reloaded = Device.find(device.id)
    third = reloaded.build_envelope!(command: "honk")
    expect(third[:counter]).to eq(3)
  end
end
